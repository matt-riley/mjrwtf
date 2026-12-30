package notification

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func TestDiscordFailureLogsDoNotExposeWebhook(t *testing.T) {
	const token = "secret-webhook-token"
	for _, tc := range []struct {
		name      string
		url       string
		transport roundTripFunc
	}{
		{"invalid request", "https://example.com/" + token + "%zz", nil},
		{"connection failure", "https://example.com/" + token, func(*http.Request) (*http.Response, error) {
			return nil, errors.New("connection failed")
		}},
		{"timeout", "https://example.com/" + token, func(*http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			opts := []DiscordNotifierOption{WithLogger(zerolog.New(&logs)), WithAsyncSend(false)}
			if tc.transport != nil {
				opts = append(opts, WithHTTPClient(&http.Client{Transport: tc.transport}))
			}
			n := NewDiscordNotifier(tc.url, opts...)
			n.NotifyError(context.Background(), ErrorContext{ErrorMessage: "test", Timestamp: time.Now()})
			if logs.Len() == 0 {
				t.Fatal("expected failure log")
			}
			if strings.Contains(logs.String(), token) {
				t.Fatal("webhook token exposed in log")
			}
		})
	}
}
