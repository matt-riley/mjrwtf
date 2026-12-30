package server

import (
	"context"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestErrorRepresentationsMatchOpenAPI(t *testing.T) {
	type response struct {
		Ref     string `yaml:"$ref"`
		Content map[string]any
	}
	var spec struct {
		Paths map[string]struct {
			Get struct{ Responses map[string]response }
		}
		Components struct{ Responses map[string]response }
	}
	data, err := os.ReadFile("../../../../openapi.yaml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(data, &spec))
	cfg := testConfig()
	cfg.RedirectRateLimitPerMinute = 1
	cfg.APIRateLimitPerMinute = 1
	db := setupTestDB(t)
	defer db.Close()
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, srv.Shutdown(context.Background())) }()
	request := func(path, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		w := httptest.NewRecorder()
		srv.Router().ServeHTTP(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, path, expected string, status int) {
		t.Helper()
		require.Equal(t, status, w.Code)
		media, _, parseErr := mime.ParseMediaType(w.Header().Get("Content-Type"))
		require.NoError(t, parseErr)
		require.Equal(t, expected, media)
		entry := spec.Paths[path].Get.Responses[strconv.Itoa(status)]
		if entry.Ref != "" {
			entry = spec.Components.Responses[strings.TrimPrefix(entry.Ref, "#/components/responses/")]
		}
		require.Contains(t, entry.Content, media)
		if media == "application/json" {
			require.JSONEq(t, `{"error":"Too Many Requests: rate limit exceeded"}`, w.Body.String())
		} else {
			require.Contains(t, w.Body.String(), "<html")
		}
	}
	// A failed lookup exercises the redirect handler's HTML error page.
	require.NoError(t, db.Close())
	check(request("/abc123", ""), "/{shortCode}", "text/html", 500)
	request("/api/urls", "")
	for path, pattern := range map[string]string{"/abc123": "/{shortCode}", "/api/urls": "/api/urls"} {
		for accept, want := range map[string]string{"": "application/json", "application/json": "application/json", "text/html": "text/html"} {
			w := request(path, accept)
			check(w, pattern, want, 429)
			retry, parseErr := strconv.Atoi(w.Header().Get("Retry-After"))
			require.NoError(t, parseErr)
			require.Positive(t, retry)
		}
	}
}

func TestAPIErrorContracts(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	srv, err := New(testConfig(), db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	_, err = db.Exec("INSERT INTO urls(short_code, original_url, created_by) VALUES ('owned', 'https://example.com', 'other')")
	require.NoError(t, err)
	spec, err := os.ReadFile("../../../../openapi.yaml")
	require.NoError(t, err)
	guide, err := os.ReadFile("../../../../docs-site/src/content/docs/api/index.md")
	require.NoError(t, err)
	for _, tc := range []struct {
		method, path, body string
		code               int
		message, allow     string
	}{
		{"GET", "/api/nope", "", 404, "API route not found", ""},
		{"GET", "/api/urls/nope/foo", "", 404, "API route not found", ""},
		{"PUT", "/api/urls", "", 405, "method not allowed", "GET, HEAD, POST"},
		{"POST", "/api/urls/owned", "", 405, "method not allowed", "DELETE"},
		{"PUT", "/api/urls/owned/analytics", "", 405, "method not allowed", "GET, HEAD"},
		{"PUT", "/create", "", 405, "", "GET, HEAD, POST"},
		{"DELETE", "/login", "", 405, "", "GET, HEAD, POST"},
		{"GET", "/api/urls", "", 401, "Unauthorized: missing authorization header", ""},
		{"POST", "/api/urls", `{"original_url":"ftp://example.com"}`, 400, "URL scheme must be http or https", ""},
		{"POST", "/api/urls", `{"original_url":"https://exa mple.com"}`, 400, "invalid original URL format", ""},
		{"GET", "/api/urls/unknown/analytics", "", 404, "url not found", ""},
		{"DELETE", "/api/urls/owned", "", 403, "unauthorized: you can only delete URLs you created", ""},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.code != 401 {
				r.Header.Set("Authorization", "Bearer test-token")
			}
			w := httptest.NewRecorder()
			srv.Router().ServeHTTP(w, r)
			require.Equal(t, tc.code, w.Code, w.Body.String())
			if tc.code == 401 {
				require.Equal(t, "Bearer", w.Header().Get("WWW-Authenticate"))
			}
			if tc.allow != "" {
				require.Equal(t, tc.allow, w.Header().Get("Allow"))
			}
			if tc.message != "" {
				require.Equal(t, "application/json", w.Header().Get("Content-Type"))
				require.JSONEq(t, `{"error":"`+tc.message+`"}`, w.Body.String())
				require.Contains(t, string(spec), `error: "`+tc.message+`"`)
				require.Contains(t, string(guide), `"error": "`+tc.message+`"`)
			}
		})
	}
}
