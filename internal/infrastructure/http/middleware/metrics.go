package middleware

import (
	"bufio"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/matt-riley/mjrwtf/internal/infrastructure/metrics"
)

// PrometheusMetrics returns a middleware that records HTTP request metrics
func PrometheusMetrics(m *metrics.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Wrap the response writer to capture status code
			wrapped := &metricsResponseWriter{
				ResponseWriter: w,
				status:         http.StatusOK,
			}

			next.ServeHTTP(wrapped, r)

			// Record metrics
			duration := time.Since(start).Seconds()
			status := strconv.Itoa(wrapped.status)

			// Normalize path to avoid high cardinality
			// Replace dynamic segments with placeholders
			path := normalizePath(r.URL.Path)

			m.RecordHTTPRequest(normalizeMethod(r.Method), path, status, duration)
		})
	}
}

// metricsResponseWriter wraps http.ResponseWriter to capture status code
type metricsResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (rw *metricsResponseWriter) WriteHeader(status int) {
	if !rw.wroteHeader {
		rw.status = status
		rw.wroteHeader = true
		rw.ResponseWriter.WriteHeader(status)
	}
}

func (rw *metricsResponseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.WriteHeader(http.StatusOK)
	}
	return rw.ResponseWriter.Write(b)
}

// Flush implements http.Flusher
func (rw *metricsResponseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack implements http.Hijacker
func (rw *metricsResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := rw.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

// Push implements http.Pusher
func (rw *metricsResponseWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := rw.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

// normalizePath maps requests to a fixed set of route labels.
func normalizePath(path string) string {
	switch path {
	case "/", "/health", "/ready", "/metrics", "/dashboard", "/create",
		"/about", "/admin", "/api", "/login", "/logout",
		"/register", "/settings", "/favicon.ico", "/robots.txt", "/api/urls", "/api/urls/":
		return strings.Clone(path)
	}

	parts := strings.SplitN(path, "/", 6)
	if len(parts) == 4 && parts[0] == "" && parts[1] == "api" && parts[2] == "urls" && parts[3] != "" {
		return "/api/urls/{shortCode}"
	}
	if len(parts) == 5 && parts[0] == "" && parts[1] == "api" && parts[2] == "urls" && parts[3] != "" && parts[4] == "analytics" {
		return "/api/urls/{shortCode}/analytics"
	}
	if len(parts) == 2 && parts[0] == "" && parts[1] != "" {
		for _, c := range parts[1] {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
				return "unknown"
			}
		}
		return "/{shortCode}"
	}
	return "unknown"
}

// normalizeMethod prevents arbitrary request methods from creating metric series.
func normalizeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return strings.Clone(method)
	default:
		return "unknown"
	}
}
