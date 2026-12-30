package handlers

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/application"
	domainurl "github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/session"
)

func newTestSessionStore(t *testing.T) *session.Store {
	store := session.NewStore(24 * time.Hour)
	t.Cleanup(func() {
		store.Shutdown()
	})
	return store
}

func TestPageHandler_Home(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	sessionStore := newTestSessionStore(t)
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, sessionStore, false)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	handler.Home(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected text/html content type, got %s", contentType)
	}

	body := w.Body.String()
	if !strings.Contains(body, "mjr.wtf") {
		t.Error("expected body to contain 'mjr.wtf'")
	}
	if strings.Count(body, `href="https://docs.mjr.wtf/api/"`) != 2 || strings.Contains(body, `href="/api/urls"`) {
		t.Error("desktop and mobile API links must point to the public API documentation")
	}
	if !strings.Contains(body, "Welcome to mjr.wtf") {
		t.Error("expected body to contain 'Welcome to mjr.wtf'")
	}
}

func TestPageHandler_NotFound(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
	w := httptest.NewRecorder()

	handler.NotFound(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected text/html content type, got %s", contentType)
	}

	body := w.Body.String()
	if !strings.Contains(body, "404") {
		t.Error("expected body to contain '404'")
	}
	if !strings.Contains(body, "Page Not Found") {
		t.Error("expected body to contain 'Page Not Found'")
	}
}

func TestPageHandler_InternalError(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/error", nil)
	w := httptest.NewRecorder()

	testMessage := "Test error message"
	handler.InternalError(w, req, testMessage)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected text/html content type, got %s", contentType)
	}

	body := w.Body.String()
	if !strings.Contains(body, "500") {
		t.Error("expected body to contain '500'")
	}
	if !strings.Contains(body, "Internal Server Error") {
		t.Error("expected body to contain 'Internal Server Error'")
	}
	if !strings.Contains(body, testMessage) {
		t.Errorf("expected body to contain error message '%s'", testMessage)
	}
}

func TestPageHandler_InternalError_EmptyMessage(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/error", nil)
	w := httptest.NewRecorder()

	handler.InternalError(w, req, "")

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "500") {
		t.Error("expected body to contain '500'")
	}
}

func TestPageHandler_CreatePage_GET(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/create", nil)
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "text/html") {
		t.Errorf("expected text/html content type, got %s", contentType)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Create Short URL") {
		t.Error("expected body to contain 'Create Short URL'")
	}
	if !strings.Contains(body, "original_url") {
		t.Error("expected body to contain URL input field")
	}
	if !strings.Contains(body, "auth_token") {
		t.Error("expected body to contain auth token field")
	}
}

func TestPageHandler_CreatePage_POST_Success(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{
		executeFunc: func(ctx context.Context, req application.CreateURLRequest) (*application.CreateURLResponse, error) {
			return &application.CreateURLResponse{
				ShortCode:   "abc123",
				ShortURL:    "http://localhost:8080/abc123",
				OriginalURL: req.OriginalURL,
			}, nil
		},
	}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "https://example.com/very/long/url")
	form.Add("auth_token", "test-token")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/create" {
		t.Fatalf("expected redirect to create page, got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	get := httptest.NewRequest(http.MethodGet, "/create", nil)
	for _, cookie := range resp.Cookies() {
		get.AddCookie(cookie)
	}
	w = httptest.NewRecorder()
	handler.CreatePage(w, get)

	body := w.Body.String()
	if !strings.Contains(body, "URL Shortened Successfully") {
		t.Error("expected body to contain success message")
	}
	if !strings.Contains(body, "abc123") {
		t.Error("expected body to contain short code")
	}
	if !strings.Contains(body, "http://localhost:8080/abc123") {
		t.Error("expected body to contain short URL")
	}
}

func TestPageHandler_CreatePage_POST_MissingURL(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("auth_token", "test-token")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "URL is required") {
		t.Error("expected body to contain error message about missing URL")
	}
}

func TestPageHandler_CreatePage_POST_MissingToken(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "https://example.com")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Authentication token is required") {
		t.Error("expected body to contain error message about missing token")
	}
}

func TestPageHandler_CreatePage_POST_UseCaseError(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{
		executeFunc: func(ctx context.Context, req application.CreateURLRequest) (*application.CreateURLResponse, error) {
			return nil, fmt.Errorf("failed to create shortened URL: %w", errors.New("URL scheme must be http or https"))
		},
	}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "ftp://not-a-valid-url")
	form.Add("auth_token", "test-token")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	// Since the mock doesn't wrap the error properly, it will return 500
	// In real usage, the use case wraps domain errors which are then mapped correctly
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "An error occurred") {
		t.Error("expected body to contain generic error message")
	}
}

func TestPageHandler_CreatePage_POST_DomainError(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{
		executeFunc: func(ctx context.Context, req application.CreateURLRequest) (*application.CreateURLResponse, error) {
			// Return a properly wrapped domain error
			return nil, fmt.Errorf("failed to shorten URL: %w", errors.New("URL scheme must be http or https"))
		},
	}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "ftp://example.com")
	form.Add("auth_token", "test-token")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	// Generic errors that don't match domain errors return 500
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}
}

func TestPageHandler_CreatePage_MethodNotAllowed(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodPut, "/create", nil)
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", resp.StatusCode)
	}
}

func TestPageHandler_CreatePage_POST_InvalidToken(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{}
	handler := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"correct-token"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "https://example.com")
	form.Add("auth_token", "wrong-token")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler.CreatePage(w, req)

	resp := w.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Invalid authentication token") {
		t.Error("expected body to contain invalid token error message")
	}
}

func TestPageHandler_CreatePage_POST_Success_SecondaryToken(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{
		executeFunc: func(ctx context.Context, req application.CreateURLRequest) (*application.CreateURLResponse, error) {
			return &application.CreateURLResponse{
				ShortCode:   "abc123",
				ShortURL:    "http://localhost:8080/abc123",
				OriginalURL: req.OriginalURL,
			}, nil
		},
	}
	h := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"tokenA", "tokenB"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "https://example.com")
	form.Add("auth_token", "tokenB")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.CreatePage(w, req)

	if w.Result().StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Result().StatusCode)
	}
}

func TestPageHandler_CreatePage_POST_Success_PrimaryToken(t *testing.T) {
	mockUseCase := &mockCreateURLUseCase{
		executeFunc: func(ctx context.Context, req application.CreateURLRequest) (*application.CreateURLResponse, error) {
			return &application.CreateURLResponse{
				ShortCode:   "abc123",
				ShortURL:    "http://localhost:8080/abc123",
				OriginalURL: req.OriginalURL,
			}, nil
		},
	}
	h := NewPageHandler(mockUseCase, &mockListURLsUseCase{}, []string{"tokenA", "tokenB"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("original_url", "https://example.com")
	form.Add("auth_token", "tokenA")

	req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.CreatePage(w, req)

	if w.Result().StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", w.Result().StatusCode)
	}
}

func TestPageHandler_Login_POST_Success_SecondaryToken(t *testing.T) {
	h := NewPageHandler(&mockCreateURLUseCase{}, &mockListURLsUseCase{}, []string{"tokenA", "tokenB"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("auth_token", "tokenB")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.Login(w, req)

	resp := w.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/dashboard" {
		t.Fatalf("expected redirect to /dashboard, got %q", loc)
	}
	if setCookie := resp.Header.Get("Set-Cookie"); setCookie == "" {
		t.Fatalf("expected Set-Cookie header to be set")
	}
}

func TestPageHandler_Login_POST_Success_PrimaryToken(t *testing.T) {
	h := NewPageHandler(&mockCreateURLUseCase{}, &mockListURLsUseCase{}, []string{"tokenA", "tokenB"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("auth_token", "tokenA")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.Login(w, req)

	resp := w.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected status 303, got %d", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != "/dashboard" {
		t.Fatalf("expected redirect to /dashboard, got %q", loc)
	}
	if setCookie := resp.Header.Get("Set-Cookie"); setCookie == "" {
		t.Fatalf("expected Set-Cookie header to be set")
	}
}

func TestPageHandler_Login_POST_InvalidToken(t *testing.T) {
	h := NewPageHandler(&mockCreateURLUseCase{}, &mockListURLsUseCase{}, []string{"tokenA"}, newTestSessionStore(t), false)

	form := url.Values{}
	form.Add("auth_token", "wrong")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	h.Login(w, req)

	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", w.Result().StatusCode)
	}
}

func TestPageHandler_Dashboard_TailscaleUser_ShowsIdentityAndHidesLogout(t *testing.T) {
	listUseCase := &mockListURLsUseCase{executeFunc: func(ctx context.Context, req application.ListURLsRequest) (*application.ListURLsResponse, error) {
		return &application.ListURLsResponse{URLs: []application.URLResponse{}, Total: 0}, nil
	}}

	h := NewPageHandler(&mockCreateURLUseCase{}, listUseCase, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	ctx := context.WithValue(req.Context(), middleware.TailscaleUserKey, &middleware.TailscaleUserProfile{LoginName: "alice@example.com"})
	ctx = context.WithValue(ctx, middleware.UserIDKey, "alice@example.com")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	h.Dashboard(w, req)

	resp := w.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Logged in as") {
		t.Fatalf("expected dashboard to include logged-in identity")
	}
	if !strings.Contains(body, "alice@example.com") {
		t.Fatalf("expected dashboard to include tailscale login")
	}
	if !strings.Contains(body, "mailto:alice@example.com") {
		t.Fatalf("expected dashboard identity to be a mailto link")
	}
	if strings.Contains(body, "action=\"/logout\"") {
		t.Fatalf("expected logout form to be hidden in Tailscale mode")
	}
}

func TestPageHandler_Dashboard_SessionAuth_ShowsLogoutAndHidesTailscaleIdentity(t *testing.T) {
	listUseCase := &mockListURLsUseCase{executeFunc: func(ctx context.Context, req application.ListURLsRequest) (*application.ListURLsResponse, error) {
		return &application.ListURLsResponse{URLs: []application.URLResponse{}, Total: 0}, nil
	}}

	h := NewPageHandler(&mockCreateURLUseCase{}, listUseCase, []string{"test-token"}, newTestSessionStore(t), false)

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	ctx := context.WithValue(req.Context(), middleware.SessionUserIDKey, "session-user")
	req = req.WithContext(ctx)
	w := httptest.NewRecorder()

	h.Dashboard(w, req)

	resp := w.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	body := w.Body.String()
	if strings.Contains(body, "Logged in as") {
		t.Fatalf("expected dashboard to not include tailscale identity")
	}
	if !strings.Contains(body, "action=\"/logout\"") {
		t.Fatalf("expected logout form to be shown for session auth")
	}
}

func TestCreateRetainsEscapedURLOnFailure(t *testing.T) {
	const original = `https://example.com/?q="><script>&x=1`
	for _, tc := range []struct {
		token  string
		err    error
		status int
	}{
		{"wrong-secret", nil, 401},
		{"valid-secret", domainurl.ErrInvalidOriginalURL, 400},
		{"valid-secret", errors.New("storage failed"), 500},
	} {
		uc := &mockCreateURLUseCase{executeFunc: func(context.Context, application.CreateURLRequest) (*application.CreateURLResponse, error) {
			return nil, tc.err
		}}
		h := NewPageHandler(uc, nil, []string{"valid-secret"}, newTestSessionStore(t), false)
		form := url.Values{"original_url": {original}, "auth_token": {tc.token}}
		req := httptest.NewRequest(http.MethodPost, "/create", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.CreatePage(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `value="`+html.EscapeString(original)+`"`) || strings.Contains(w.Body.String(), tc.token) {
			t.Errorf("status %d: unexpected form response for %d", w.Code, tc.status)
		}
	}
}
