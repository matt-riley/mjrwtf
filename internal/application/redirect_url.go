package application

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/domain/urlstatus"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/metrics"
	"github.com/rs/zerolog"
)

const (
	// DefaultMaxWorkers is the default number of worker goroutines for async click recording
	DefaultMaxWorkers = 100
	// bufferSizeMultiplier determines the channel buffer size relative to worker count
	bufferSizeMultiplier = 2
)

// RedirectRequest contains the data needed to redirect and track a short URL
type RedirectRequest struct {
	SkipAnalytics bool
	ShortCode     string
	Referrer      string
	UserAgent     string
	Country       string
}

// RedirectResponse contains the result of a redirect lookup
type RedirectResponse struct {
	OriginalURL string

	IsGone         bool
	GoneStatusCode int
	ArchiveURL     *string
}

// clickRecordTask represents a task to record a click
type clickRecordTask struct {
	clickedAt time.Time
	urlID     int64
	shortCode string
	referrer  string
	country   string
	userAgent string
}

// RedirectURLUseCase handles redirecting short URLs and tracking analytics
type RedirectURLUseCase struct {
	urlRepo       url.Repository
	statusRepo    urlstatus.Repository
	clickRepo     click.Repository
	clickTaskChan chan clickRecordTask
	workerCtx     context.Context
	cancelWorkers context.CancelFunc
	workersDone   chan struct{}
	stopped       bool

	workersWg    sync.WaitGroup
	callbackMu   sync.RWMutex
	submitMu     sync.RWMutex
	maxWorkers   int
	queueSize    int
	logger       zerolog.Logger
	metrics      *metrics.Metrics
	shutdownOnce sync.Once

	onClickRecorded func()
}

// RedirectURLOptions configures RedirectURLUseCase.
type RedirectURLOptions struct {
	MaxWorkers int
	QueueSize  int
	Logger     *zerolog.Logger
	Metrics    *metrics.Metrics
	StatusRepo urlstatus.Repository
}

// NewRedirectURLUseCase creates a new RedirectURLUseCase with bounded concurrency for click recording.
func NewRedirectURLUseCase(urlRepo url.Repository, clickRepo click.Repository) *RedirectURLUseCase {
	return NewRedirectURLUseCaseWithWorkers(urlRepo, clickRepo, DefaultMaxWorkers)
}

// NewRedirectURLUseCaseWithWorkers creates a new RedirectURLUseCase with custom worker count.
func NewRedirectURLUseCaseWithWorkers(urlRepo url.Repository, clickRepo click.Repository, maxWorkers int) *RedirectURLUseCase {
	return NewRedirectURLUseCaseWithOptions(urlRepo, clickRepo, RedirectURLOptions{MaxWorkers: maxWorkers})
}

// NewRedirectURLUseCaseWithOptions creates a new RedirectURLUseCase with custom configuration.
func NewRedirectURLUseCaseWithOptions(urlRepo url.Repository, clickRepo click.Repository, opts RedirectURLOptions) *RedirectURLUseCase {
	maxWorkers := opts.MaxWorkers
	if maxWorkers <= 0 {
		maxWorkers = DefaultMaxWorkers
	}

	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = maxWorkers * bufferSizeMultiplier
	}

	logger := zerolog.Nop()
	if opts.Logger != nil {
		logger = *opts.Logger
	}

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	uc := &RedirectURLUseCase{
		urlRepo:       urlRepo,
		statusRepo:    opts.StatusRepo,
		clickRepo:     clickRepo,
		clickTaskChan: make(chan clickRecordTask, queueSize),
		workerCtx:     workerCtx, cancelWorkers: cancelWorkers, workersDone: make(chan struct{}),
		maxWorkers: maxWorkers,
		queueSize:  queueSize,
		logger:     logger,
		metrics:    opts.Metrics,
	}

	uc.updateQueueDepth()

	uc.workersWg.Add(maxWorkers)
	for i := 0; i < maxWorkers; i++ {
		go uc.clickRecordWorker()
	}

	return uc
}

// WithClickCallback sets an optional callback to be invoked after click recording (for testing)
func (uc *RedirectURLUseCase) WithClickCallback(callback func()) *RedirectURLUseCase {
	uc.callbackMu.Lock()
	uc.onClickRecorded = callback
	uc.callbackMu.Unlock()
	return uc
}

// Shutdown waits for all accepted tasks to finish.
func (uc *RedirectURLUseCase) Shutdown() {
	_ = uc.ShutdownContext(context.Background())
}

// ShutdownContext stops accepting clicks and drains the queue until ctx expires.
func (uc *RedirectURLUseCase) ShutdownContext(ctx context.Context) error {
	uc.shutdownOnce.Do(func() {
		uc.submitMu.Lock()
		uc.stopped = true
		close(uc.clickTaskChan)
		uc.submitMu.Unlock()

		go func() {
			uc.workersWg.Wait()
			uc.cancelWorkers()
			uc.updateQueueDepth()
			close(uc.workersDone)
		}()
	})

	select {
	case <-uc.workersDone:
		return nil
	case <-ctx.Done():
		uc.cancelWorkers()
		// A blocked writer may never return. Account for unclaimed tasks here.
		dropped := 0
		for range uc.clickTaskChan {
			dropped++
		}
		if dropped > 0 && uc.metrics != nil && uc.metrics.RedirectClickDroppedTotal != nil {
			uc.metrics.RedirectClickDroppedTotal.Add(float64(dropped))
		}
		uc.updateQueueDepth()
		uc.logger.Warn().Err(ctx.Err()).Int("queued_dropped", dropped).Msg("click recording interrupted during shutdown")
		return ctx.Err()
	}
}

// clickRecordWorker processes click recording tasks from the channel.
func (uc *RedirectURLUseCase) clickRecordWorker() {
	defer uc.workersWg.Done()

	for task := range uc.clickTaskChan {
		uc.callbackMu.RLock()
		cb := uc.onClickRecorded
		uc.callbackMu.RUnlock()

		if uc.workerCtx.Err() != nil {
			uc.dropTask("shutdown deadline expired")
			continue
		}

		uc.updateQueueDepth()

		newClick, err := click.NewClickAt(task.urlID, task.referrer, task.country, task.userAgent, task.clickedAt)
		if err != nil {
			uc.recordFailure(err, "failed to create click entity")
			if cb != nil {
				cb()
			}
			continue
		}

		if err := uc.clickRepo.Record(uc.workerCtx, newClick); err != nil {
			uc.recordFailure(err, "failed to record click")
		}

		if cb != nil {
			cb()
		}
	}
}

// Execute performs the redirect lookup and records analytics asynchronously
func (uc *RedirectURLUseCase) Execute(ctx context.Context, req RedirectRequest) (*RedirectResponse, error) {
	foundURL, err := uc.urlRepo.FindByShortCode(ctx, req.ShortCode)
	if err != nil {
		return nil, err
	}

	var resp RedirectResponse
	resp.OriginalURL = foundURL.OriginalURL

	if uc.statusRepo != nil {
		st, err := uc.statusRepo.GetByURLID(ctx, foundURL.ID)
		if err != nil {
			return nil, err
		}
		if st != nil && st.IsGone() {
			resp.IsGone = true
			resp.ArchiveURL = st.ArchiveURL
			resp.GoneStatusCode = http.StatusGone
			if st.LastStatusCode != nil && urlstatus.IsGoneStatusCode(int(*st.LastStatusCode)) {
				resp.GoneStatusCode = int(*st.LastStatusCode)
			}
		}
	}

	if req.SkipAnalytics {
		return &resp, nil
	}

	// Count successful redirects independently of analytics queue capacity or write failures.
	if !resp.IsGone && uc.metrics != nil {
		uc.metrics.RecordURLClick(req.ShortCode)
	}
	referrer, userAgent := click.BoundHeaders(req.Referrer, req.UserAgent)
	uc.enqueueClick(clickRecordTask{
		clickedAt: time.Now().UTC(),
		urlID:     foundURL.ID,
		shortCode: req.ShortCode,
		referrer:  referrer,
		country:   req.Country,
		userAgent: userAgent,
	})

	return &resp, nil
}

func (uc *RedirectURLUseCase) enqueueClick(task clickRecordTask) {
	uc.submitMu.RLock()
	defer uc.submitMu.RUnlock()

	if uc.stopped {
		uc.dropTask("shutdown in progress")
		return
	}

	select {
	case uc.clickTaskChan <- task:
		uc.updateQueueDepth()
	default:
		uc.dropTask("queue full")
	}
}

func (uc *RedirectURLUseCase) updateQueueDepth() {
	if uc.metrics == nil || uc.metrics.RedirectClickQueueDepth == nil {
		return
	}
	uc.metrics.RedirectClickQueueDepth.Set(float64(len(uc.clickTaskChan)))
}

func (uc *RedirectURLUseCase) dropTask(reason string) {
	if uc.metrics != nil && uc.metrics.RedirectClickDroppedTotal != nil {
		uc.metrics.RedirectClickDroppedTotal.Inc()
	}
	uc.updateQueueDepth()
	uc.logger.Warn().
		Str("reason", reason).
		Int("queue_size", uc.queueSize).
		Int("queue_depth", len(uc.clickTaskChan)).
		Msg("dropping redirect click analytics")
}

func (uc *RedirectURLUseCase) recordFailure(err error, msg string) {
	if uc.metrics != nil && uc.metrics.RedirectClickRecordFailuresTotal != nil {
		uc.metrics.RedirectClickRecordFailuresTotal.Inc()
	}
	uc.logger.Error().Err(err).Msg(msg)
}
