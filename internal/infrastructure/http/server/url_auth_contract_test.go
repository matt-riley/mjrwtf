package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
)

func TestStandardURLRouteAuthenticationContract(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	srv, err := New(testConfig(), db, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	sess, err := srv.sessionStore.Create("authenticated-user")
	if err != nil {
		t.Fatal(err)
	}

	for _, route := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/api/urls", `{"original_url":"https://example.com"}`, http.StatusCreated},
		{http.MethodGet, "/api/urls", "", http.StatusOK},
		{http.MethodDelete, "/api/urls/missing", "", http.StatusNotFound},
		{http.MethodGet, "/api/urls/missing/analytics", "", http.StatusNotFound},
	} {
		for _, auth := range []string{"session", "bearer", "none"} {
			t.Run(route.method+route.path+"/"+auth, func(t *testing.T) {
				req := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
				if route.method == http.MethodPost {
					req.Header.Set("Content-Type", "application/json")
				}
				switch auth {
				case "session":
					req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: sess.ID})
				case "bearer":
					req.Header.Set("Authorization", "Bearer test-token")
				}
				rec := httptest.NewRecorder()
				srv.router.ServeHTTP(rec, req)
				want := route.status
				if auth == "none" {
					want = http.StatusUnauthorized
				}
				if rec.Code != want {
					t.Errorf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
				}
			})
		}
	}
}
