package server

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestShutdownDrainsInFlightRedirect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db := setupTestDB(t)
	defer db.Close()
	link := &url.URL{ShortCode: "drain", OriginalURL: "https://example.com", CreatedBy: "user", CreatedAt: time.Now()}
	require.NoError(t, repository.NewSQLiteURLRepository(db).Create(ctx, link))
	srv, err := New(testConfig(), db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer srv.httpServer.Close()
	go func() { _ = srv.httpServer.Serve(listener) }()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	srv.httpServer.RegisterOnShutdown(func() { _ = conn.Close() })
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+listener.Addr().String()+"/drain", nil)
	require.NoError(t, err)
	status := make(chan int, 1)
	go func() {
		resp, requestErr := client.Do(req)
		if requestErr != nil {
			status <- 0
			return
		}
		defer resp.Body.Close()
		status <- resp.StatusCode
	}()
	require.Eventually(t, func() bool { return db.Stats().WaitCount > 0 }, time.Second, time.Millisecond)
	require.NoError(t, srv.Shutdown(ctx))
	require.Equal(t, http.StatusFound, <-status)
	count, err := repository.NewSQLiteClickRepository(db).GetTotalClickCount(ctx, link.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}

type blockedRecorder struct {
	click.Repository
	started chan context.Context
	release chan struct{}
}

func (b blockedRecorder) Record(ctx context.Context, _ *click.Click) error {
	b.started <- ctx
	<-b.release
	return ctx.Err()
}

func TestShutdownLimitsBlockedClickWrite(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	urls := repository.NewSQLiteURLRepository(db)
	link := &url.URL{ShortCode: "blocked", OriginalURL: "https://example.com", CreatedBy: "user", CreatedAt: time.Now()}
	require.NoError(t, urls.Create(context.Background(), link))
	recorder := blockedRecorder{started: make(chan context.Context, 2), release: make(chan struct{})}

	m := metrics.New()
	uc := application.NewRedirectURLUseCaseWithOptions(urls, recorder, application.RedirectURLOptions{Metrics: m, MaxWorkers: 1})
	defer func() { close(recorder.release); uc.Shutdown() }()
	srv := &Server{httpServer: &http.Server{}, redirectUseCase: uc}
	for range 2 {
		_, err := uc.Execute(context.Background(), application.RedirectRequest{ShortCode: "blocked"})
		require.NoError(t, err)
	}
	writeCtx := <-recorder.started
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- srv.Shutdown(ctx) }()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(time.Second):
		t.Fatal("shutdown waited for a blocked writer")
	}
	require.ErrorIs(t, writeCtx.Err(), context.Canceled)
	require.EqualValues(t, 1, testutil.ToFloat64(m.RedirectClickDroppedTotal))
}

func TestShutdownConcurrentSubmissions(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	urls := repository.NewSQLiteURLRepository(db)
	link := &url.URL{ShortCode: "concurrent", OriginalURL: "https://example.com", CreatedBy: "user", CreatedAt: time.Now()}
	require.NoError(t, urls.Create(context.Background(), link))
	m := metrics.New()
	clicks := repository.NewSQLiteClickRepository(db)
	uc := application.NewRedirectURLUseCaseWithOptions(urls, clicks, application.RedirectURLOptions{Metrics: m, MaxWorkers: 2, QueueSize: 32})
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			<-start
			_, err := uc.Execute(context.Background(), application.RedirectRequest{ShortCode: "concurrent"})
			if err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	uc.Shutdown()
	wg.Wait()
	count, err := clicks.GetTotalClickCount(context.Background(), link.ID)
	require.NoError(t, err)
	require.Equal(t, float64(32), float64(count)+testutil.ToFloat64(m.RedirectClickDroppedTotal))
}

// Defer immediately after New so workers drain before the earlier db.Close defer.
func stopFixture(t testing.TB, srv *Server) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Errorf("shutdown server fixture: %v", err)
	}
}
