package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/stretchr/testify/require"
)

func TestGeoIPRedirectAnalytics(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.GeoIPEnabled = true
	// Synthetic MMDB maps 128.0.0.0/1 to GB and leaves the other half unmapped.
	cfg.GeoIPDatabase = "testdata/country.mmdb"
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	ctx := context.Background()
	defer func() { require.NoError(t, srv.Shutdown(ctx)) }()
	link, err := url.NewURL("geo123", "https://example.com", "authenticated-user")
	require.NoError(t, err)
	require.NoError(t, repository.NewSQLiteURLRepository(db).Create(ctx, link))
	for _, addr := range []string{"192.0.2.1:1234", "127.0.0.1:1234"} {
		req := httptest.NewRequest(http.MethodGet, "/geo123", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		srv.Router().ServeHTTP(rec, req)
		require.Equal(t, http.StatusFound, rec.Code)
	}
	require.NoError(t, srv.Shutdown(ctx))
	require.Empty(t, srv.geoIP.LookupCountry(ctx, "192.0.2.1"))
	req := httptest.NewRequest(http.MethodGet, "/api/urls/geo123/analytics", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var stats application.GetAnalyticsResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&stats))
	require.EqualValues(t, 2, stats.TotalClicks)
	require.Equal(t, map[string]int64{"GB": 1}, stats.ByCountry)
}

func TestGeoIPStartup(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.GeoIPDatabase = "missing.mmdb"
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	require.NoError(t, srv.Shutdown(context.Background()))
	cfg.GeoIPEnabled = true
	_, err = New(cfg, db, testLogger())
	require.Error(t, err)
}
