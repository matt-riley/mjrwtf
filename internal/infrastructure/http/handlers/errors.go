package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
)

// ErrorResponse represents a JSON error response
type ErrorResponse struct {
	Error string `json:"error"`
}

// respondJSON writes a JSON response
func respondJSON(w http.ResponseWriter, data interface{}, statusCode int) {
	w.Header().Set("Content-Type", "application/json")

	// Encode to a buffer first to catch errors before writing status code
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(data); err != nil {
		// Log error and send internal server error
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"failed to encode response"}`))
		return
	}

	w.WriteHeader(statusCode)
	_, _ = w.Write(buf.Bytes())
}

// respondError writes a JSON error response
func respondError(w http.ResponseWriter, message string, statusCode int) {
	respondJSON(w, ErrorResponse{Error: message}, statusCode)
}

// APINotFound keeps unmatched routes in the same envelope as handler errors.
func APINotFound(w http.ResponseWriter, _ *http.Request) {
	respondError(w, "API route not found", http.StatusNotFound)
}

// APIMethodNotAllowed derives Allow from registered routes, since chi's
// default responder no longer supplies it when a custom handler is installed.
func APIMethodNotAllowed(routes chi.Routes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var allowed []string
		for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if routes.Match(chi.NewRouteContext(), method, chi.RouteContext(r.Context()).RoutePath) {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) == 0 {
			APINotFound(w, r)
			return
		}
		w.Header().Set("Allow", strings.Join(allowed, ", "))
		respondError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleDomainError maps domain errors to HTTP status codes
// This is a shared helper function used across handlers to maintain consistent error responses
func handleDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, url.ErrURLNotFound):
		respondError(w, url.ErrURLNotFound.Error(), http.StatusNotFound)
	case errors.Is(err, url.ErrDuplicateShortCode):
		respondError(w, url.ErrDuplicateShortCode.Error(), http.StatusConflict)
	case errors.Is(err, url.ErrInvalidShortCode):
		respondError(w, url.ErrInvalidShortCode.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrEmptyShortCode):
		respondError(w, url.ErrEmptyShortCode.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrInvalidOriginalURL):
		respondError(w, url.ErrInvalidOriginalURL.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrEmptyOriginalURL):
		respondError(w, url.ErrEmptyOriginalURL.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrInvalidCreatedBy):
		respondError(w, url.ErrInvalidCreatedBy.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrUnauthorizedDeletion):
		respondError(w, url.ErrUnauthorizedDeletion.Error(), http.StatusForbidden)
	case errors.Is(err, url.ErrUnauthorizedAnalytics):
		respondError(w, url.ErrUnauthorizedAnalytics.Error(), http.StatusForbidden)
	case errors.Is(err, url.ErrMissingURLScheme):
		respondError(w, url.ErrMissingURLScheme.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrInvalidURLScheme):
		respondError(w, url.ErrInvalidURLScheme.Error(), http.StatusBadRequest)
	case errors.Is(err, url.ErrMissingURLHost):
		respondError(w, url.ErrMissingURLHost.Error(), http.StatusBadRequest)
	default:
		respondError(w, "internal server error", http.StatusInternalServerError)
	}
}

// parseQueryInt parses an integer query parameter with a default value
func parseQueryInt(r *http.Request, key string, defaultValue int) int {
	valueStr := r.URL.Query().Get(key)
	if valueStr == "" {
		return defaultValue
	}

	value, err := strconv.Atoi(valueStr)
	if err != nil {
		return defaultValue
	}

	return value
}

const maxJSONBodyBytes int64 = 1 << 20 // 1MB

type jsonUnknownFieldError struct {
	Field string
}

func (e *jsonUnknownFieldError) Error() string {
	if e.Field == "" {
		return "unknown field"
	}
	return "unknown field: " + e.Field
}

// decodeJSONBody decodes a JSON request body with strict validation including size limits,
// unknown field rejection, and single-value enforcement.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		// encoding/json returns an *errors.errorString for unknown fields, so normalize it
		// into a typed error we can match on without depending on string checks elsewhere.
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			field := strings.TrimPrefix(err.Error(), "json: unknown field ")
			field = strings.Trim(field, "\"")
			return &jsonUnknownFieldError{Field: field}
		}
		return err
	}

	// Ensure there's only one JSON value.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON value")
	}

	return nil
}

// respondJSONDecodeError writes an appropriate error response based on the JSON decoding error type.
func respondJSONDecodeError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		respondError(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}

	var unknownFieldErr *jsonUnknownFieldError
	if errors.As(err, &unknownFieldErr) {
		respondError(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		respondError(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	var unmarshalTypeErr *json.UnmarshalTypeError
	if errors.As(err, &unmarshalTypeErr) {
		respondError(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if errors.Is(err, io.ErrUnexpectedEOF) {
		respondError(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	respondError(w, "invalid JSON", http.StatusBadRequest)
}
