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
