package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/domain/urlstatus"
	"github.com/stretchr/testify/require"
)

func TestHeadRoutes(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.URLStatusCheckerEnabled = true
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	ts := httptest.NewServer(srv.Router())
	defer ts.Close()
	client := ts.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	now := time.Now()
	link := &url.URL{ShortCode: "probe", OriginalURL: "https://example.com", CreatedAt: now, CreatedBy: "test-token"}
	require.NoError(t, repository.NewSQLiteURLRepository(db).Create(t.Context(), link))
	probe := func(path string, want int) {
		t.Helper()
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodHead, ts.URL+path, nil)
		require.NoError(t, reqErr)
		req.Header.Set("Authorization", "Bearer test-token")
		resp, requestErr := client.Do(req)
		require.NoError(t, requestErr)
		defer resp.Body.Close()
		require.Equal(t, want, resp.StatusCode, path)
		body, readErr := io.ReadAll(resp.Body)
		require.NoError(t, readErr)
		require.Empty(t, body)
		if want == http.StatusFound {
			require.Equal(t, link.OriginalURL, resp.Header.Get("Location"))
		}
	}
	for _, path := range []string{"/", "/health", "/ready", "/api/urls", "/login", "/create"} {
		probe(path, http.StatusOK)
	}
	probe("/probe", http.StatusFound)
	for _, code := range []int64{404, 410} {
		require.NoError(t, repository.NewSQLiteURLStatusRepository(db).Upsert(t.Context(), &urlstatus.URLStatus{URLID: link.ID, LastCheckedAt: &now, GoneAt: &now, LastStatusCode: &code}))
		probe("/probe", int(code))
	}
	stopFixture(t, srv)
	var clicks int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM clicks").Scan(&clicks))
	require.Zero(t, clicks)
}

func TestCheckerTogglePreservesStoredStatus(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	link, err := url.NewURL("toggle", "https://example.com", "owner")
	require.NoError(t, err)
	require.NoError(t, repository.NewSQLiteURLRepository(db).Create(t.Context(), link))
	now := time.Now()
	code := int64(http.StatusGone)
	require.NoError(t, repository.NewSQLiteURLStatusRepository(db).Upsert(t.Context(), &urlstatus.URLStatus{URLID: link.ID, GoneAt: &now, LastCheckedAt: &now, LastStatusCode: &code}))
	for _, enabled := range []bool{true, false, true} {
		cfg := testConfig()
		cfg.URLStatusCheckerEnabled = enabled
		srv, err := New(cfg, db, testLogger())
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		srv.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/toggle", nil))
		stopFixture(t, srv)
		if enabled {
			require.Equal(t, 410, rec.Code)
		} else {
			require.Equal(t, 302, rec.Code)
			require.Equal(t, link.OriginalURL, rec.Header().Get("Location"))
		}
	}
}
