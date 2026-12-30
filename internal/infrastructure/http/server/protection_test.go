package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/tailscale"
	"github.com/stretchr/testify/require"
)

func protectedFixture(t *testing.T, tailnet bool) *Server {
	t.Helper()
	db := setupTestDB(t)
	t.Cleanup(func() { db.Close() })
	var opts []ServerOption
	if tailnet {
		client := &mockWhoIsClient{profile: &middleware.TailscaleUserProfile{LoginName: "alice@example.com"}}
		opts = []ServerOption{WithTailscaleServer(&tailscale.Server{}), WithTailscaleClient(client)}
	}
	srv, err := New(testConfig(), db, testLogger(), opts...)
	require.NoError(t, err)
	t.Cleanup(func() { stopFixture(t, srv) })
	return srv
}

func TestTailnetBrowserProtection(t *testing.T) {
	srv := protectedFixture(t, true)
	for _, tc := range []struct {
		method, path, origin, site, media string
		want                              int
	}{
		{"OPTIONS", "/api/urls", "https://other.example", "", "", 403},
		{"POST", "/api/urls", "https://other.example", "", "text/plain", 403},
		{"POST", "/api/urls", "https://other.example", "", "application/json", 403},
		{"DELETE", "/api/urls/abc", "", "cross-site", "", 403},
		{"DELETE", "/api/urls/abc", "null", "", "", 403},
		{"POST", "/create", "https://other.example", "", "application/x-www-form-urlencoded", 403},
		{"POST", "/api/urls", "", "", "text/plain", 415},
		{"POST", "/api/urls", "http://example.com", "same-origin", "application/json; charset=utf-8", 201},
		{"GET", "/api/urls", "https://other.example", "", "", 403},
		{"HEAD", "/dashboard", "", "cross-site", "", 403},
		{"POST", "/api/urls", "", "", "application/json", 201},
		{"GET", "/api/urls", "", "", "", 200},
		{"GET", "/dashboard", "", "", "", 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"original_url":"https://example.org"}`))
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.site != "" {
			req.Header.Set("Sec-Fetch-Site", tc.site)
		}
		if tc.media != "" {
			req.Header.Set("Content-Type", tc.media)
		}
		if tc.method == "OPTIONS" {
			req.Header.Set("Access-Control-Request-Method", "POST")
		}
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)
		if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%+v got %d CORS %q", tc, w.Code, w.Header().Get("Access-Control-Allow-Origin"))
		}
		if tc.method == "GET" || tc.method == "HEAD" {
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		}
	}
}

func TestFormProtection(t *testing.T) {
	for _, tc := range []struct {
		path    string
		tailnet bool
	}{{"/login", false}, {"/create", false}, {"/create", true}} {
		name := strings.TrimPrefix(tc.path, "/")
		if tc.tailnet {
			name += "-tailnet"
		}
		t.Run(name, func(t *testing.T) {
			srv := protectedFixture(t, tc.tailnet)
			submit := func(body string, i int) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
				req.ContentLength = -1
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("X-Forwarded-For", "192.0.2."+strconv.Itoa(i))
				req.Header.Set("X-Real-IP", strings.Repeat("x", 100+i))
				w := httptest.NewRecorder()
				srv.router.ServeHTTP(w, req)
				return w
			}
			require.Equal(t, 413, submit("auth_token="+strings.Repeat("a", 16384), 0).Code)
			for i := 1; i < 10; i++ {
				body := "auth_token=invalid&original_url=https://example.com"
				want := http.StatusUnauthorized
				if tc.tailnet {
					body = "original_url="
					want = http.StatusBadRequest
				}
				require.Equal(t, want, submit(body, i).Code)
			}
			limited := submit("auth_token=invalid", 10)
			require.Equal(t, 429, limited.Code)
			require.NotEmpty(t, limited.Header().Get("Retry-After"))
			w := httptest.NewRecorder()
			srv.router.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			require.Equal(t, 200, w.Code)
			require.Positive(t, srv.httpServer.MaxHeaderBytes)
		})
	}
}

func TestAuthenticatedAPINoStore(t *testing.T) {
	srv := protectedFixture(t, false)
	req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
	req.Header.Set("Authorization", "Bearer "+testConfig().AuthToken)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestSessionBrowserProtection(t *testing.T) {
	srv := protectedFixture(t, false)
	sess, err := srv.sessionStore.Create("alice")
	require.NoError(t, err)
	for _, tc := range []struct {
		method, path, origin, site, media string
		want                              int
	}{
		{"POST", "/api/urls", "https://sibling.example.com", "same-site", "text/plain", 403},
		{"POST", "/api/urls", "https://sibling.example.com", "", "application/json", 403},
		{"DELETE", "/api/urls/abc", "", "same-site", "", 403},
		{"POST", "/api/urls", "", "", "text/plain", 415},
		{"GET", "/logout", "", "", "", 405},
		{"POST", "/logout", "https://sibling.example.com", "same-site", "", 403},
		{"POST", "/login", "https://sibling.example.com", "same-site", "", 403},
		{"POST", "/api/urls", "http://example.com", "same-origin", "application/json", 201},
		{"POST", "/logout", "http://example.com", "same-origin", "", 303},
		{"GET", "/api/urls", "", "", "", 401},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"original_url":"https://example.org"}`))
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: sess.ID})
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.site != "" {
			req.Header.Set("Sec-Fetch-Site", tc.site)
		}
		if tc.media != "" {
			req.Header.Set("Content-Type", tc.media)
		}
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, req)
		require.Equal(t, tc.want, w.Code, "%+v", tc)
	}
}

func TestTailnetCreateUsesDashboardIdentity(t *testing.T) {
	srv := protectedFixture(t, true)
	req := httptest.NewRequest("POST", "/create", strings.NewReader("original_url=https://example.com/owned"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	require.Equal(t, 303, w.Code)
	get := httptest.NewRequest("GET", w.Header().Get("Location"), nil)
	for _, cookie := range w.Result().Cookies() {
		get.AddCookie(cookie)
	}
	w = httptest.NewRecorder()
	srv.router.ServeHTTP(w, get)
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), "URL Shortened Successfully")
	require.NotContains(t, w.Body.String(), `name="auth_token"`)
	w = httptest.NewRecorder()
	srv.router.ServeHTTP(w, httptest.NewRequest("GET", "/dashboard", nil))
	require.Contains(t, w.Body.String(), "https://example.com/owned")
}

func TestPageFallbacksAndStylesheet(t *testing.T) {
	srv := protectedFixture(t, false)
	for _, tc := range []struct {
		path   string
		status int
		media  string
	}{
		{"/a/b", 404, "text/html"},
		{"/api/no/such/route", 404, "application/json"},
		{"/assets/site.css", 200, "text/css"},
	} {
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		require.Equal(t, tc.status, w.Code, tc.path)
		require.Contains(t, w.Header().Get("Content-Type"), tc.media)
		if tc.status == 200 {
			require.Contains(t, w.Header().Get("Cache-Control"), "max-age=")
			require.Contains(t, w.Body.String(), ".hidden")
		}
	}
}
