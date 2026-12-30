package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestURLCreationPayloadContract(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	srv, err := New(testConfig(), db, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })

	for _, tc := range []struct {
		name   string
		body   string
		status int
	}{
		{"minimal", `{"original_url":"https://example.com"}`, http.StatusCreated},
		{"unknown field", `{"original_url":"https://example.com","extra":true}`, http.StatusBadRequest},
		{"oversized", `{"original_url":"https://example.com/` + strings.Repeat("x", 1<<20) + `"}`, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/urls", strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer test-token")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			srv.router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
		})
	}
}
