package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/domain/urlstatus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestServer_RedirectEndpoint tests the public redirect endpoint
func TestServer_RedirectEndpoint(t *testing.T) {
	tests := []struct {
		name             string
		shortCode        string
		existingURL      *url.URL
		referrer         string
		userAgent        string
		goneStatusCode   int
		expectedStatus   int
		expectedLocation string
		checkLocation    bool
	}{
		{
			name:      "oversized analytics headers still redirect",
			shortCode: "largeheaders",
			existingURL: &url.URL{
				ShortCode: "largeheaders", OriginalURL: "https://example.com/test",
				CreatedBy: "test-user", CreatedAt: time.Now(),
			},
			referrer:       "https://example.com/" + strings.Repeat("r", 100000),
			userAgent:      strings.Repeat("u", 100000),
			expectedStatus: http.StatusFound, expectedLocation: "https://example.com/test", checkLocation: true,
		},
		{
			name:      "successful redirect",
			shortCode: "test123",
			existingURL: &url.URL{
				ShortCode:   "test123",
				OriginalURL: "https://example.com/test",
				CreatedBy:   "test-user",
				CreatedAt:   time.Now(),
			},
			referrer:         "https://google.com",
			userAgent:        "Mozilla/5.0",
			expectedStatus:   http.StatusFound,
			expectedLocation: "https://example.com/test",
			checkLocation:    true,
		},
		{
			name:      "redirect without referrer",
			shortCode: "noref123",
			existingURL: &url.URL{
				ShortCode:   "noref123",
				OriginalURL: "https://example.com/test",
				CreatedBy:   "test-user",
				CreatedAt:   time.Now(),
			},
			referrer:         "",
			userAgent:        "Mozilla/5.0",
			expectedStatus:   http.StatusFound,
			expectedLocation: "https://example.com/test",
			checkLocation:    true,
		},
		{
			name:      "gone URL returns 404",
			shortCode: "gone404",
			existingURL: &url.URL{
				ShortCode:   "gone404",
				OriginalURL: "https://example.com/gone404",
				CreatedBy:   "test-user",
				CreatedAt:   time.Now(),
			},
			goneStatusCode: http.StatusNotFound,
			expectedStatus: http.StatusNotFound,
			checkLocation:  false,
		},
		{
			name:      "gone URL returns 410",
			shortCode: "gone410",
			existingURL: &url.URL{
				ShortCode:   "gone410",
				OriginalURL: "https://example.com/gone410",
				CreatedBy:   "test-user",
				CreatedAt:   time.Now(),
			},
			goneStatusCode: http.StatusGone,
			expectedStatus: http.StatusGone,
			checkLocation:  false,
		},
		{
			name:           "short code not found",
			shortCode:      "notfound",
			existingURL:    nil,
			expectedStatus: http.StatusNotFound,
			checkLocation:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig()
			cfg.URLStatusCheckerEnabled = tt.goneStatusCode != 0

			db := setupTestDB(t)
			defer db.Close()

			srv, err := New(cfg, db, testLogger())
			require.NoError(t, err)
			t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

			ctx := context.Background()

			// Create test URL if provided
			if tt.existingURL != nil {
				urlRepo := repository.NewSQLiteURLRepository(db)
				require.NoError(t, urlRepo.Create(ctx, tt.existingURL))

				if tt.goneStatusCode != 0 {
					statusRepo := repository.NewSQLiteURLStatusRepository(db)
					now := time.Now()
					code := int64(tt.goneStatusCode)
					require.NoError(t, statusRepo.Upsert(ctx, &urlstatus.URLStatus{
						URLID:          tt.existingURL.ID,
						GoneAt:         &now,
						LastStatusCode: &code,
					}))
				}
			}

			req := httptest.NewRequest(http.MethodGet, "/"+tt.shortCode, nil)
			if tt.referrer != "" {
				req.Header.Set("Referer", tt.referrer)
			}
			if tt.userAgent != "" {
				req.Header.Set("User-Agent", tt.userAgent)
			}

			rec := httptest.NewRecorder()

			srv.router.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)

			location := rec.Header().Get("Location")
			if tt.checkLocation {
				assert.Equal(t, tt.expectedLocation, location)
			} else {
				assert.Empty(t, location)
			}

			if tt.goneStatusCode != 0 {
				assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
				assert.Contains(t, rec.Body.String(), "Link unavailable")
				assert.Contains(t, rec.Body.String(), fmt.Sprintf("HTTP %d", tt.goneStatusCode))
			}
		})
	}
}

// TestServer_RedirectWithAnalytics tests that analytics are tracked
func TestServer_RedirectWithAnalytics(t *testing.T) {
	cfg := testConfig()

	db := setupTestDB(t)
	defer db.Close()

	srv, err := New(cfg, db, testLogger())
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	// Create a test URL directly via repository
	urlRepo := repository.NewSQLiteURLRepository(db)
	clickRepo := repository.NewSQLiteClickRepository(db)

	testURL := &url.URL{
		ShortCode:   "analytics123",
		OriginalURL: "https://example.com/analytics",
		CreatedBy:   "test-user",
		CreatedAt:   time.Now(),
	}

	ctx := context.Background()
	if createErr := urlRepo.Create(ctx, testURL); createErr != nil {
		t.Fatalf("failed to create test URL: %v", createErr)
	}

	// Make redirect request
	req := httptest.NewRequest(http.MethodGet, "/analytics123", nil)
	req.Header.Set("Referer", "https://google.com")
	req.Header.Set("User-Agent", "TestAgent/1.0")

	rec := httptest.NewRecorder()
	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Errorf("expected status %d, got %d", http.StatusFound, rec.Code)
	}

	// Wait a moment for async analytics to be recorded
	time.Sleep(100 * time.Millisecond)

	// Verify click was recorded
	// Get the URL from database to get its ID
	savedURL, err := urlRepo.FindByShortCode(ctx, "analytics123")
	if err != nil {
		t.Fatalf("failed to find URL: %v", err)
	}

	clickCount, err := clickRepo.GetTotalClickCount(ctx, savedURL.ID)
	if err != nil {
		t.Fatalf("failed to get click count: %v", err)
	}

	if clickCount != 1 {
		t.Errorf("expected 1 click, got %d", clickCount)
	}
}

// TestServer_RedirectPreservesURL tests that redirects preserve the original URL intact
func TestServer_RedirectPreservesURL(t *testing.T) {
	tests := []struct {
		name        string
		shortCode   string
		originalURL string
	}{
		{
			name:        "URL with query parameters",
			shortCode:   "query123",
			originalURL: "https://example.com/path?query=value&foo=bar",
		},
		{
			name:        "URL with encoded characters",
			shortCode:   "encoded123",
			originalURL: "https://example.com/path?q=hello%20world&special=%26%3D%3F",
		},
		{
			name:        "URL with fragment",
			shortCode:   "fragment123",
			originalURL: "https://example.com/page#section",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig()

			db := setupTestDB(t)
			defer db.Close()

			srv, err := New(cfg, db, testLogger())
			if err != nil {
				t.Fatalf("failed to create server: %v", err)
			}
			t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

			// Create test URL
			urlRepo := repository.NewSQLiteURLRepository(db)
			testURL := &url.URL{
				ShortCode:   tt.shortCode,
				OriginalURL: tt.originalURL,
				CreatedBy:   "test-user",
				CreatedAt:   time.Now(),
			}

			ctx := context.Background()
			if err := urlRepo.Create(ctx, testURL); err != nil {
				t.Fatalf("failed to create test URL: %v", err)
			}

			req := httptest.NewRequest(http.MethodGet, "/"+tt.shortCode, nil)
			rec := httptest.NewRecorder()

			srv.router.ServeHTTP(rec, req)

			if rec.Code != http.StatusFound {
				t.Errorf("expected status %d, got %d", http.StatusFound, rec.Code)
			}

			location := rec.Header().Get("Location")
			if location != tt.originalURL {
				t.Errorf("expected location '%s', got '%s'", tt.originalURL, location)
			}
		})
	}
}

// TestServer_RedirectVsAPIRoutes tests that redirect routes don't conflict with API routes
func TestServer_RedirectVsAPIRoutes(t *testing.T) {
	cfg := testConfig()

	db := setupTestDB(t)
	defer db.Close()

	srv, err := New(cfg, db, testLogger())
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	tests := []struct {
		name           string
		path           string
		expectedStatus int
	}{
		{
			name:           "health endpoint works",
			path:           "/health",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "API endpoint requires auth",
			path:           "/api/urls",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "nonexistent short code returns 404",
			path:           "/notfound",
			expectedStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := http.MethodGet
			if strings.Contains(tt.path, "/api/urls") && tt.path == "/api/urls" {
				// For API endpoints, use GET to list
				method = http.MethodGet
			}

			req := httptest.NewRequest(method, tt.path, nil)
			rec := httptest.NewRecorder()

			srv.router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}
		})
	}
}

type fixedLink struct {
	url.Repository
	link *url.URL
}

func (f fixedLink) FindByShortCode(context.Context, string) (*url.URL, error) {
	return f.link, nil
}

type gatedRecorder struct {
	click.Repository
	pending chan *click.Click
}

func (g gatedRecorder) Record(_ context.Context, c *click.Click) error {
	g.pending <- c
	return nil
}

func TestQueuedClickRetainsRedirectTime(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	defer db.Close()
	link, err := url.NewURL("queued", "https://example.com", "user")
	require.NoError(t, err)
	require.NoError(t, repository.NewSQLiteURLRepository(db).Create(ctx, link))
	var recorded *click.Click
	var accepted time.Time
	synctest.Test(t, func(t *testing.T) {
		recorder := gatedRecorder{pending: make(chan *click.Click)}
		uc := application.NewRedirectURLUseCaseWithWorkers(fixedLink{link: link}, recorder, 1)
		req := application.RedirectRequest{ShortCode: "queued"}
		_, execErr := uc.Execute(ctx, req)
		require.NoError(t, execErr)
		synctest.Wait()
		midnight := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
		time.Sleep(time.Until(midnight.Add(-time.Second)))
		accepted = time.Now().UTC()
		_, execErr = uc.Execute(ctx, req)
		require.NoError(t, execErr)
		time.Sleep(2 * time.Second)
		<-recorder.pending
		recorded = <-recorder.pending
		uc.Shutdown()
	})
	require.True(t, recorded.ClickedAt.Equal(accepted), "recorded %s instead of %s", recorded.ClickedAt, accepted)
	clicks := repository.NewSQLiteClickRepository(db)
	require.NoError(t, clicks.Record(ctx, recorded))
	stats, err := clicks.GetStatsByURL(ctx, link.ID)
	require.NoError(t, err)
	require.Equal(t, map[string]int64{accepted.Format(time.DateOnly): 1}, stats.ByDate)
	window, err := clicks.GetStatsByURLAndTimeRange(ctx, link.ID, accepted.Add(-time.Second), accepted)
	require.NoError(t, err)
	require.EqualValues(t, 1, window.TotalCount)
}
