package handlers

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/matt-riley/mjrwtf/internal/adapters/http/templates/pages"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/geolocation"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
)

// RedirectUseCase defines the interface for redirect operations
type RedirectUseCase interface {
	Execute(ctx context.Context, req application.RedirectRequest) (*application.RedirectResponse, error)
}

// RedirectHandler handles HTTP redirect requests
type RedirectHandler struct {
	redirectUseCase RedirectUseCase
	lookup          geolocation.LookupService
}

// NewRedirectHandler creates a new RedirectHandler
func NewRedirectHandler(redirectUseCase RedirectUseCase) *RedirectHandler {
	return &RedirectHandler{
		redirectUseCase: redirectUseCase,
	}
}

// WithGeolocation enables country lookup for the direct client address.
func (h *RedirectHandler) WithGeolocation(lookup geolocation.LookupService) *RedirectHandler {
	h.lookup = lookup
	return h
}

// Redirect handles GET /:shortCode - Redirect to original URL
func (h *RedirectHandler) Redirect(w http.ResponseWriter, r *http.Request) {
	// Extract short code from URL path
	shortCode := chi.URLParam(r, "shortCode")
	if shortCode == "" {
		http.NotFound(w, r)
		return
	}

	// Extract analytics data from request
	referrer := r.Header.Get("Referer")
	userAgent := r.Header.Get("User-Agent")
	country := ""
	if h.lookup != nil && r.Method != http.MethodHead {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		country = h.lookup.LookupCountry(r.Context(), host)
	}

	// Execute redirect use case
	resp, err := h.redirectUseCase.Execute(r.Context(), application.RedirectRequest{
		ShortCode:     shortCode,
		SkipAnalytics: r.Method == http.MethodHead,
		Referrer:      referrer,
		UserAgent:     userAgent,
		Country:       country,
	})

	if err != nil {
		handleRedirectError(w, r, err)
		return
	}

	if resp.IsGone {
		w.Header().Set("Cache-Control", "no-store")
		var buf bytes.Buffer
		if renderErr := pages.Gone(resp.OriginalURL, resp.GoneStatusCode, resp.ArchiveURL).Render(r.Context(), &buf); renderErr != nil {
			http.Error(w, "Link unavailable", resp.GoneStatusCode)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(resp.GoneStatusCode)
		_, _ = w.Write(buf.Bytes())
		return
	}

	// Redirect to original URL with 302 status code
	http.Redirect(w, r, resp.OriginalURL, http.StatusFound)
}

// handleRedirectError maps redirect errors to HTTP responses
func handleRedirectError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, url.ErrURLNotFound) {
		// Render HTML 404 page for not found errors
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if renderErr := pages.NotFound().Render(r.Context(), w); renderErr != nil {
			// Fallback to plain text if template rendering fails
			_, _ = w.Write([]byte("Not Found"))
		}
		return
	}
	// For other errors, render HTML 500 page
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	if renderErr := pages.InternalError("An error occurred while processing your request").Render(r.Context(), w); renderErr != nil {
		// Fallback to plain text if template rendering fails
		_, _ = w.Write([]byte("Internal Server Error"))
	}
}
