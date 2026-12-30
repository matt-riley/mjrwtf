package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestURLMetricsReflectTraffic(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, srv.Shutdown(context.Background())) }()
	request := func(method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer test-token")
		if path == "/create" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		srv.Router().ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, rec.Body.String())
		return rec.Body.String()
	}
	scrape := func(active int) string {
		t.Helper()
		body := request(http.MethodGet, "/metrics", "", http.StatusOK)
		require.Contains(t, body, fmt.Sprintf("mjrwtf_urls_active_total %d\n", active))
		return body
	}
	scrape(0)
	created := request(http.MethodPost, "/api/urls", `{"original_url":"https://example.com"}`, http.StatusCreated)
	var link struct {
		ShortCode string `json:"short_code"`
	}
	require.NoError(t, json.Unmarshal([]byte(created), &link))
	require.NotEmpty(t, link.ShortCode)
	scrape(1)
	request(http.MethodPost, "/create", "original_url=https%3A%2F%2Fexample.org&auth_token=test-token", http.StatusSeeOther)
	scrape(2)
	request(http.MethodPost, "/api/urls", `{"original_url":""}`, http.StatusBadRequest)
	scrape(2)
	request(http.MethodGet, "/"+link.ShortCode, "", http.StatusFound)
	request(http.MethodGet, "/missing", "", http.StatusNotFound)
	body := scrape(2)
	require.Contains(t, body, `mjrwtf_url_clicks_total{short_code="all"} 1`+"\n")
	require.Equal(t, 1, strings.Count(body, "mjrwtf_url_clicks_total{"))
	request(http.MethodDelete, "/api/urls/"+link.ShortCode, "", http.StatusNoContent)
	scrape(1)
	request(http.MethodDelete, "/api/urls/"+link.ShortCode, "", http.StatusNotFound)
	scrape(1)
	require.NoError(t, srv.Shutdown(context.Background()))
	restarted, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	srv = restarted
	scrape(1)
}
