package application

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/domain/urlstatus"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeURLStatusRepo struct {
	due     []*urlstatus.DueURL
	mu      sync.Mutex
	upserts []*urlstatus.URLStatus
}

func TestURLStatusChecker_BlocksLocalDestination(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	for _, destination := range []string{server.URL, "http://localhost:" + port} {
		repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{{URLID: 1, OriginalURL: destination}}}
		checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{}, zerolog.Nop())
		transport, ok := checker.client.Transport.(*http.Transport)
		require.True(t, ok)
		require.Nil(t, transport.Proxy)
		_, err := checker.fetchStatusCode(t.Context(), destination)
		require.ErrorContains(t, err, "blocked non-public address")
		checker.RunOnce(t.Context())
		require.Len(t, repo.upserts, 1)
		assert.Nil(t, repo.upserts[0].GoneAt)
		assert.Nil(t, repo.upserts[0].LastStatusCode)
	}
}

func TestURLStatusChecker_DestinationPolicy(t *testing.T) {
	for _, host := range []string{
		"0.0.0.0", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.169.254",
		"172.16.0.1", "192.168.0.1", "192.0.2.1", "198.18.0.1", "224.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:127.0.0.1", "fc00::1", "fe80::1%en0", "ff02::1",
		"64:ff9b::a00:1", "2001:db8::1", "2002:7f00:1::1",
	} {
		err := checkDestination(t.Context(), "tcp", net.JoinHostPort(host, "80"), nil)
		assert.ErrorContains(t, err, "blocked non-public address", host)
	}
	for _, host := range []string{"8.8.8.8", "::ffff:8.8.8.8", "2606:4700:4700::1111"} {
		assert.NoError(t, checkDestination(t.Context(), "tcp", net.JoinHostPort(host, "443"), nil), host)
	}
	assert.Error(t, checkDestination(t.Context(), "tcp", "example.com:80", nil))
}

func (r *fakeURLStatusRepo) GetByURLID(ctx context.Context, urlID int64) (*urlstatus.URLStatus, error) {
	return nil, nil
}

func (r *fakeURLStatusRepo) Upsert(ctx context.Context, status *urlstatus.URLStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *status
	r.upserts = append(r.upserts, &cp)
	return nil
}

func (r *fakeURLStatusRepo) ListDueForStatusCheck(ctx context.Context, aliveCutoff, goneCutoff time.Time, limit int) ([]*urlstatus.DueURL, error) {
	return r.due, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestURLStatusChecker_RunOnce_UpsertsAndClearsGoneOnAlive(t *testing.T) {
	fixedNow := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	goneAt := fixedNow.Add(-48 * time.Hour)
	archiveURL := "https://example.com/archive"
	archiveCheckedAt := fixedNow.Add(-24 * time.Hour)

	due := &urlstatus.DueURL{
		URLID:            123,
		ShortCode:        "abc",
		OriginalURL:      "https://example.com/alive",
		GoneAt:           &goneAt,
		ArchiveURL:       &archiveURL,
		ArchiveCheckedAt: &archiveCheckedAt,
	}

	repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", req.Method)
		}
		if req.URL.String() != due.OriginalURL {
			t.Fatalf("url = %s, want %s", req.URL.String(), due.OriginalURL)
		}
		if ua := req.Header.Get("User-Agent"); ua == "" {
			t.Fatal("expected User-Agent header")
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("ok")),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}

	checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{BatchSize: 10, Concurrency: 1}, zerolog.Nop(),
		WithURLStatusCheckerHTTPClient(client),
		WithURLStatusCheckerNow(func() time.Time { return fixedNow }),
	)

	checker.RunOnce(context.Background())

	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.upserts, 1)
	got := repo.upserts[0]
	require.Equal(t, due.URLID, got.URLID)
	require.NotNil(t, got.LastCheckedAt)
	assert.True(t, got.LastCheckedAt.Equal(fixedNow))
	require.NotNil(t, got.LastStatusCode)
	assert.Equal(t, int64(http.StatusOK), *got.LastStatusCode)
	assert.Nil(t, got.GoneAt)
	assert.Nil(t, got.ArchiveURL)
	assert.Nil(t, got.ArchiveCheckedAt)
}

func TestURLStatusChecker_RunOnce_UpsertsGoneAndPreservesArchiveWhenLookupDisabled(t *testing.T) {
	fixedNow := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	archiveURL := "https://example.com/archive"
	archiveCheckedAt := fixedNow.Add(-24 * time.Hour)

	due := &urlstatus.DueURL{
		URLID:            456,
		ShortCode:        "def",
		OriginalURL:      "https://example.com/gone",
		ArchiveURL:       &archiveURL,
		ArchiveCheckedAt: &archiveCheckedAt,
	}

	repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Body:       io.NopCloser(strings.NewReader("not found")),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}

	checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{BatchSize: 10, Concurrency: 1}, zerolog.Nop(),
		WithURLStatusCheckerHTTPClient(client),
		WithURLStatusCheckerNow(func() time.Time { return fixedNow }),
	)

	checker.RunOnce(context.Background())

	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.upserts, 1)
	got := repo.upserts[0]
	require.NotNil(t, got.GoneAt)
	assert.True(t, got.GoneAt.Equal(fixedNow))
	require.NotNil(t, got.LastStatusCode)
	assert.Equal(t, int64(http.StatusNotFound), *got.LastStatusCode)
	// When lookup is disabled, archive metadata is preserved on gone URLs.
	require.NotNil(t, got.ArchiveURL)
	assert.Equal(t, archiveURL, *got.ArchiveURL)
	require.NotNil(t, got.ArchiveCheckedAt)
	assert.True(t, got.ArchiveCheckedAt.Equal(archiveCheckedAt))
}

func TestURLStatusChecker_RunOnce_UpsertsOnFetchErrorWithoutNetwork(t *testing.T) {
	fixedNow := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	goneAt := fixedNow.Add(-72 * time.Hour)

	due := &urlstatus.DueURL{
		URLID:       789,
		ShortCode:   "ghi",
		OriginalURL: "https://example.com/error",
		GoneAt:      &goneAt,
	}

	repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}

	expectedErr := errors.New("boom")
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, expectedErr
	})}

	checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{BatchSize: 10, Concurrency: 1}, zerolog.Nop(),
		WithURLStatusCheckerHTTPClient(client),
		WithURLStatusCheckerNow(func() time.Time { return fixedNow }),
	)

	checker.RunOnce(context.Background())

	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.upserts, 1)
	got := repo.upserts[0]
	require.NotNil(t, got.LastCheckedAt)
	assert.True(t, got.LastCheckedAt.Equal(fixedNow))
	assert.Nil(t, got.LastStatusCode)
	require.NotNil(t, got.GoneAt)
	assert.True(t, got.GoneAt.Equal(goneAt))
}

func TestURLStatusChecker_SkipsSensitiveArchiveLookups(t *testing.T) {
	for _, original := range []string{
		"https://example.com/path?token=secret", "https://example.com/path?",
		"https://example.com/path#secret", "https://example.com/path#",
		"https://user:secret@example.com/path", "https://example.com/%zz",
	} {
		archive := "https://web.archive.org/old"
		due := &urlstatus.DueURL{URLID: 1, OriginalURL: original, ArchiveURL: &archive}
		repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			assert.Equal(t, "example.com", req.URL.Hostname())
			return &http.Response{StatusCode: http.StatusGone, Body: http.NoBody}, nil
		})}
		checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{ArchiveLookupEnabled: true}, zerolog.Nop(),
			WithURLStatusCheckerHTTPClient(client))
		checker.RunOnce(t.Context())
		require.Len(t, repo.upserts, 1)
		assert.Nil(t, repo.upserts[0].ArchiveURL)
		assert.Nil(t, repo.upserts[0].ArchiveCheckedAt)
	}
}

func TestURLStatusChecker_RequestErrorsDoNotLogURLs(t *testing.T) {
	for _, original := range []string{"https://example.com/?token=secret", "https://example.com/secret"} {
		var logs bytes.Buffer
		repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{{URLID: 1, OriginalURL: original}}}
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "example.com" && req.URL.RawQuery == "" {
				return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
			}
			return nil, errors.New("request failed")
		})}
		checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{ArchiveLookupEnabled: true}, zerolog.New(&logs),
			WithURLStatusCheckerHTTPClient(client))
		checker.RunOnce(t.Context())
		require.Contains(t, logs.String(), "failed")
		assert.NotContains(t, logs.String(), "secret")
	}
}

func TestURLStatusChecker_RunOnce_PerformsArchiveLookupWhenEnabled(t *testing.T) {
	fixedNow := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	orig := "https://example.com/gone"
	wantArchive := "https://web.archive.org/web/20200101000000/https://example.com/gone"

	due := &urlstatus.DueURL{
		URLID:            999,
		ShortCode:        "zzz",
		OriginalURL:      orig,
		ArchiveCheckedAt: nil,
	}

	repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if ua := req.Header.Get("User-Agent"); ua == "" {
			t.Fatal("expected User-Agent header")
		}

		switch {
		case req.URL.String() == orig:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		case req.URL.Host == "archive.org" && req.URL.Path == "/wayback/available":
			if got := req.URL.Query().Get("url"); got != orig {
				t.Fatalf("wayback query url = %q, want %q", got, orig)
			}
			body := `{"archived_snapshots":{"closest":{"available":true,"url":"` + wantArchive + `"}}}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		default:
			t.Fatalf("unexpected request: %s", req.URL.String())
			return nil, nil
		}
	})}

	checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{BatchSize: 10, Concurrency: 1, ArchiveLookupEnabled: true}, zerolog.Nop(),
		WithURLStatusCheckerHTTPClient(client),
		WithURLStatusCheckerNow(func() time.Time { return fixedNow }),
	)

	checker.RunOnce(context.Background())

	repo.mu.Lock()
	defer repo.mu.Unlock()
	require.Len(t, repo.upserts, 1)
	got := repo.upserts[0]
	require.NotNil(t, got.ArchiveCheckedAt)
	assert.True(t, got.ArchiveCheckedAt.Equal(fixedNow))
	require.NotNil(t, got.ArchiveURL)
	assert.Equal(t, wantArchive, *got.ArchiveURL)
}

func TestURLStatusChecker_TransientFailuresPreserveGoneRedirect(t *testing.T) {
	ctx := context.Background()
	for _, gone := range []int{http.StatusNotFound, http.StatusGone} {
		t.Run(http.StatusText(gone), func(t *testing.T) {
			now := time.Now()
			archive := "https://web.archive.org/example"
			due := &urlstatus.DueURL{URLID: 1, ShortCode: "gone", OriginalURL: "https://example.com", ArchiveURL: &archive, ArchiveCheckedAt: &now}
			repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{due}}
			urls := newMockURLRepository()
			urls.urls[due.ShortCode] = &url.URL{ID: due.URLID, ShortCode: due.ShortCode, OriginalURL: due.OriginalURL, CreatedBy: "user", CreatedAt: now}
			statuses := &mockURLStatusRepository{}
			redirect := NewRedirectURLUseCaseWithOptions(urls, newMockClickRepository(), RedirectURLOptions{MaxWorkers: 1, QueueSize: 8, StatusRepo: statuses})
			defer redirect.Shutdown()

			var code int
			client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				if code == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{BatchSize: 1, Concurrency: 1}, zerolog.Nop(), WithURLStatusCheckerHTTPClient(client))
			for i, observation := range []int{gone, 0, http.StatusServiceUnavailable, 408, 425, 429, 401, 403, http.StatusOK, http.StatusFound} {
				code = observation
				if code == http.StatusFound {
					// Start the redirect recovery check from the same confirmed state.
					original := repo.upserts[0]
					due.GoneAt, due.LastStatusCode = original.GoneAt, original.LastStatusCode
					due.ArchiveURL, due.ArchiveCheckedAt = original.ArchiveURL, original.ArchiveCheckedAt
				}
				checker.RunOnce(ctx)
				require.Len(t, repo.upserts, i+1)
				st := repo.upserts[i]
				statuses.status = st
				due.LastStatusCode = st.LastStatusCode
				due.GoneAt = st.GoneAt
				due.ArchiveURL = st.ArchiveURL
				due.ArchiveCheckedAt = st.ArchiveCheckedAt
				resp, err := redirect.Execute(ctx, RedirectRequest{ShortCode: due.ShortCode})
				require.NoError(t, err)
				if code == http.StatusOK || code == http.StatusFound {
					assert.False(t, resp.IsGone)
					assert.Nil(t, st.GoneAt)
					assert.Nil(t, st.ArchiveURL)
					assert.Nil(t, st.ArchiveCheckedAt)
					continue
				}
				assert.True(t, resp.IsGone)
				assert.Equal(t, gone, resp.GoneStatusCode)
				assert.Equal(t, &archive, resp.ArchiveURL)
				assert.Equal(t, &now, st.ArchiveCheckedAt)
				assert.Equal(t, repo.upserts[0].GoneAt, st.GoneAt)
			}
		})
	}
}

type observedStatusRepo struct {
	fakeURLStatusRepo
	limits     []int
	persistErr error
}

func (r *observedStatusRepo) ListDueForStatusCheck(_ context.Context, _, _ time.Time, limit int) ([]*urlstatus.DueURL, error) {
	r.limits = append(r.limits, limit)
	return r.due, nil
}
func (r *observedStatusRepo) Upsert(ctx context.Context, st *urlstatus.URLStatus) error {
	if err := r.fakeURLStatusRepo.Upsert(ctx, st); err != nil {
		return err
	}
	return r.persistErr
}

func TestCheckerCancellationAndPersistenceErrors(t *testing.T) {
	for _, cancelPass := range []bool{false, true} {
		repo := &observedStatusRepo{persistErr: errors.New("write failed")}
		for id := range 4 {
			repo.due = append(repo.due, &urlstatus.DueURL{URLID: int64(id + 1), OriginalURL: "https://example.com"})
		}
		var log bytes.Buffer
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			calls++
			if cancelPass {
				cancel()
				return nil, context.Canceled
			}
			return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
		})}
		checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{Concurrency: 1}, zerolog.New(&log), WithURLStatusCheckerHTTPClient(client))
		checker.RunOnce(ctx)
		cancel()
		if cancelPass {
			require.Equal(t, 1, calls)
			require.Empty(t, repo.upserts)
			require.NotContains(t, log.String(), `"level":"error"`)
		} else {
			require.Len(t, repo.upserts, 4)
			require.Contains(t, log.String(), `"level":"error"`)
			require.Contains(t, log.String(), "write failed")
		}
	}
}

func TestCheckerScheduleAndConcurrency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &observedStatusRepo{}
		for id := range 3 {
			repo.due = append(repo.due, &urlstatus.DueURL{URLID: int64(id + 1), OriginalURL: "https://example.com"})
		}
		started := make(chan struct{}, 8)
		release := make(chan struct{})
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			started <- struct{}{}
			<-release
			return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
		})}
		checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{Enabled: true, PollInterval: time.Minute, BatchSize: 3, Concurrency: 2}, zerolog.Nop(), WithURLStatusCheckerHTTPClient(client))
		checker.Start(t.Context())
		synctest.Wait()
		assert.Len(t, started, 2)
		close(release)
		synctest.Wait()
		repo.mu.Lock()
		startupCount := len(repo.upserts)
		repo.mu.Unlock()
		assert.Equal(t, 3, startupCount)
		// Virtual time advances only when every goroutine in the bubble blocks.
		<-time.After(time.Minute)
		synctest.Wait()
		checker.Shutdown()
		require.Equal(t, []int{3, 3}, repo.limits)
		require.Len(t, repo.upserts, 6)
	})
}

func TestCheckerArchiveRecheckAndGoneSince(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	gone := now.Add(-30 * 24 * time.Hour)
	checked := now.Add(-time.Hour)
	archive := "https://web.archive.org/example"
	item := &urlstatus.DueURL{URLID: 1, OriginalURL: "https://example.com", GoneAt: &gone, ArchiveURL: &archive, ArchiveCheckedAt: &checked}
	repo := &fakeURLStatusRepo{due: []*urlstatus.DueURL{item}}
	lookups := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "archive.org" {
			lookups++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		}
		return &http.Response{StatusCode: 410, Body: http.NoBody}, nil
	})}
	checker := NewURLStatusChecker(repo, URLStatusCheckerConfig{ArchiveLookupEnabled: true, ArchiveRecheckInterval: 2 * time.Hour}, zerolog.Nop(), WithURLStatusCheckerHTTPClient(client), WithURLStatusCheckerNow(func() time.Time { return now }))
	checker.RunOnce(t.Context())
	require.Len(t, repo.upserts, 1)
	require.Zero(t, lookups)
	require.Equal(t, &archive, repo.upserts[0].ArchiveURL)
	require.Equal(t, &gone, repo.upserts[0].GoneAt)
	now = now.Add(time.Hour)
	checker.RunOnce(t.Context())
	require.Len(t, repo.upserts, 2)
	require.Equal(t, 1, lookups)
	require.Nil(t, repo.upserts[1].ArchiveURL)
	require.Equal(t, &gone, repo.upserts[1].GoneAt)
}
func TestCheckerDefaultHTTPPolicy(t *testing.T) {
	checker := NewURLStatusChecker(nil, URLStatusCheckerConfig{}, zerolog.Nop())
	require.Equal(t, 10*time.Second, checker.client.Timeout)
	// Replace only the network transport so the default redirect policy is exercised.
	checker.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/start" {
			t.Fatalf("followed redirect to %s", req.URL)
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"/next"}},
			Body:       http.NoBody,
		}, nil
	})
	code, err := checker.fetchStatusCode(t.Context(), "https://example.com/start")
	require.NoError(t, err)
	require.Equal(t, http.StatusFound, code)
}
