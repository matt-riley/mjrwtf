package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestRequestRecoveryInstrumentation(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	var logs bytes.Buffer
	srv, err := New(testConfig(), db, zerolog.New(&logs))
	require.NoError(t, err)
	defer func() { require.NoError(t, srv.Shutdown(context.Background())) }()
	srv.Router().Get("/panic", func(http.ResponseWriter, *http.Request) { panic("failure") })
	srv.Router().Get("/committed", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("late failure")
	})
	srv.Router().Get("/abort", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	for _, tc := range []struct {
		path       string
		metricPath string
		status     int
		body       string
		recovered  bool
	}{
		{"/panic", "/{shortCode}", http.StatusInternalServerError, "Internal Server Error", true},
		{"/committed", "/{shortCode}", http.StatusAccepted, "partial", true},
		{"/health", "/health", http.StatusOK, `{"status":"ok"}`, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			logs.Reset()
			rec := httptest.NewRecorder()
			srv.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			require.Equal(t, tc.status, rec.Code)
			require.Equal(t, tc.body, rec.Body.String())
			id := rec.Header().Get("X-Request-ID")
			require.NotEmpty(t, id)
			events := map[string]int{}
			for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
				var event struct {
					RequestID string `json:"request_id"`
					Message   string `json:"message"`
					Status    int    `json:"status"`
				}
				require.NoError(t, json.Unmarshal(line, &event))
				require.Equal(t, id, event.RequestID)
				if event.Message == "request completed" {
					require.Equal(t, tc.status, event.Status)
				}
				events[event.Message]++
			}
			require.Equal(t, 1, events["request completed"])
			require.Equal(t, tc.recovered, events["panic recovered"] == 1)
			scrape := httptest.NewRecorder()
			srv.Router().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
			labels := fmt.Sprintf(`{method="GET",path="%s",status="%d"} 1`, tc.metricPath, tc.status)
			for _, name := range []string{"mjrwtf_http_requests_total", "mjrwtf_http_request_duration_seconds_count"} {
				require.Equal(t, 1, strings.Count(scrape.Body.String(), name+labels+"\n"))
			}
		})
	}
	rec := httptest.NewRecorder()
	require.PanicsWithValue(t, http.ErrAbortHandler, func() {
		srv.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/abort", nil))
	})
	require.Empty(t, rec.Body.String())
}
