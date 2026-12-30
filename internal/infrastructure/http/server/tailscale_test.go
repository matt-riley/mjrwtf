package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/tailscale"
	"github.com/stretchr/testify/require"
)

// mockWhoIsClient is a mock implementation of middleware.WhoIsClient for testing.
type mockWhoIsClient struct {
	profile *middleware.TailscaleUserProfile
	err     error
}

func (m *mockWhoIsClient) WhoIs(ctx context.Context, remoteAddr string) (*middleware.TailscaleUserProfile, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.profile, nil
}

func TestNew_WithTailscaleClient(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName:   "alice@example.com",
			DisplayName: "Alice",
			NodeName:    "alice-laptop",
		},
	}

	// Create server with Tailscale client using functional option
	srv, err := New(cfg, db, testLogger(), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	if srv == nil {
		t.Fatal("expected server to be created")
	}

	if srv.TailscaleClient() != mockClient {
		t.Error("expected tailscale client to be set")
	}
}

func TestNew_WithoutTailscaleClient(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()

	// Create server without Tailscale client
	srv, err := New(cfg, db, testLogger())
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	if srv == nil {
		t.Fatal("expected server to be created")
	}

	if srv.TailscaleClient() != nil {
		t.Error("expected tailscale client to be nil")
	}
}

func TestServer_AdminRoutes_TailscaleMode(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()
	cfg.TailscaleEnabled = true

	tsServer := &tailscale.Server{}

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName:   "alice@example.com",
			DisplayName: "Alice",
			NodeName:    "alice-laptop",
		},
	}

	srv, err := New(cfg, db, testLogger(), WithTailscaleServer(tsServer), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	tests := []struct {
		name           string
		path           string
		method         string
		expectedStatus int
	}{
		{
			name:           "dashboard accessible with Tailscale auth",
			path:           "/dashboard",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "API urls accessible with Tailscale auth",
			path:           "/api/urls",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()

			srv.router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}
		})
	}
}

func TestServer_AdminRoutes_StandardMode(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()
	cfg.TailscaleEnabled = false

	// No Tailscale client - should use standard Bearer/Session auth
	srv, err := New(cfg, db, testLogger())
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	tests := []struct {
		name           string
		path           string
		method         string
		authHeader     string
		expectedStatus int
	}{
		{
			name:           "API urls requires Bearer auth",
			path:           "/api/urls",
			method:         http.MethodGet,
			authHeader:     "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "API urls accessible with Bearer token",
			path:           "/api/urls",
			method:         http.MethodGet,
			authHeader:     "Bearer test-token",
			expectedStatus: http.StatusOK,
		},
		{
			name:           "dashboard redirects to login without session",
			path:           "/dashboard",
			method:         http.MethodGet,
			authHeader:     "",
			expectedStatus: http.StatusSeeOther, // redirect to login
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			rec := httptest.NewRecorder()

			srv.router.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}
		})
	}
}

func TestServer_PublicRoutes_AccessibleInBothModes(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName:   "alice@example.com",
			DisplayName: "Alice",
			NodeName:    "alice-laptop",
		},
	}

	testCases := []struct {
		name            string
		tailscaleClient middleware.WhoIsClient
	}{
		{
			name:            "standard mode",
			tailscaleClient: nil,
		},
		{
			name:            "tailscale mode",
			tailscaleClient: mockClient,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var srv *Server
			var err error

			if tc.tailscaleClient != nil {
				cfg.TailscaleEnabled = true
				tsServer := &tailscale.Server{}
				srv, err = New(cfg, db, testLogger(), WithTailscaleServer(tsServer), WithTailscaleClient(tc.tailscaleClient))
			} else {
				cfg.TailscaleEnabled = false
				srv, err = New(cfg, db, testLogger())
			}

			if err != nil {
				t.Fatalf("failed to create server: %v", err)
			}
			defer stopFixture(t, srv)

			publicRoutes := []struct {
				path           string
				expectedStatus int
			}{
				{"/", http.StatusOK},
				{"/health", http.StatusOK},
				{"/ready", http.StatusOK},
			}

			for _, route := range publicRoutes {
				req := httptest.NewRequest(http.MethodGet, route.path, nil)
				rec := httptest.NewRecorder()

				srv.router.ServeHTTP(rec, req)

				if rec.Code != route.expectedStatus {
					t.Errorf("route %s: expected status %d, got %d", route.path, route.expectedStatus, rec.Code)
				}
			}
		})
	}
}

func TestServer_TailscaleMode_WhoIsFailure(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()
	cfg.TailscaleEnabled = true

	tsServer := &tailscale.Server{}

	mockClient := &mockWhoIsClient{
		err: context.DeadlineExceeded, // Simulate WhoIs failure
	}

	srv, err := New(cfg, db, testLogger(), WithTailscaleServer(tsServer), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	// Admin routes should return 401 when WhoIs fails
	req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
}

func TestServer_TailscaleClient_Getter(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName: "alice@example.com",
		},
	}

	srv, err := New(cfg, db, testLogger(), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	if srv.TailscaleClient() != mockClient {
		t.Error("expected TailscaleClient() to return the mock client")
	}
}

func TestServerOption_WithTailscaleClient(t *testing.T) {
	mockClient := &mockWhoIsClient{}

	opt := WithTailscaleClient(mockClient)
	if opt == nil {
		t.Fatal("expected option to be created")
	}
}

func TestServerMode_Logging(t *testing.T) {
	// This test verifies the server logs which mode it's running in.
	// Since we use zerolog.Nop() in tests, we just verify the server starts correctly.

	db := setupTestDB(t)
	defer db.Close()

	tests := []struct {
		name             string
		tailscaleEnabled bool
		tailscaleClient  middleware.WhoIsClient
		expectTailscale  bool
	}{
		{
			name:             "standard mode when disabled",
			tailscaleEnabled: false,
			tailscaleClient:  nil,
			expectTailscale:  false,
		},
		{
			name:             "tailscale mode when enabled with client",
			tailscaleEnabled: true,
			tailscaleClient: &mockWhoIsClient{
				profile: &middleware.TailscaleUserProfile{LoginName: "test@test.com"},
			},
			expectTailscale: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig()
			cfg.TailscaleEnabled = tt.tailscaleEnabled

			var srv *Server
			var err error

			if tt.tailscaleClient != nil {
				tsServer := &tailscale.Server{}
				srv, err = New(cfg, db, testLogger(), WithTailscaleServer(tsServer), WithTailscaleClient(tt.tailscaleClient))
			} else {
				srv, err = New(cfg, db, testLogger())
			}

			if err != nil {
				t.Fatalf("failed to create server: %v", err)
			}
			defer stopFixture(t, srv)

			hasTailscale := srv.TailscaleClient() != nil
			if hasTailscale != tt.expectTailscale {
				t.Errorf("expected tailscale=%v, got %v", tt.expectTailscale, hasTailscale)
			}
		})
	}
}

func TestServer_TailscaleClientWithoutServer_FallsBackToStandardAuth(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()
	cfg.TailscaleEnabled = true

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName: "alice@example.com",
		},
	}

	// Only provide Tailscale client; without a server we should fall back to standard auth.
	srv, err := New(cfg, db, testLogger(), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected standard auth (401) when Tailscale server is missing, got %d", rec.Code)
	}
}

func TestServer_WithTailscaleServer_EnablesTailscaleAuth(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	cfg := testConfig()
	cfg.TailscaleEnabled = true

	mockClient := &mockWhoIsClient{
		profile: &middleware.TailscaleUserProfile{
			LoginName: "alice@example.com",
		},
	}

	tsServer := &tailscale.Server{}

	srv, err := New(cfg, db, testLogger(), WithTailscaleServer(tsServer), WithTailscaleClient(mockClient))
	if err != nil {
		t.Fatalf("failed to create server: %v", err)
	}
	defer stopFixture(t, srv)

	if srv.TailscaleServer() != tsServer {
		t.Fatal("expected Tailscale server to be set on Server")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
	rec := httptest.NewRecorder()

	srv.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected Tailscale auth to allow request, got status %d", rec.Code)
	}
}

func TestTailscaleListeners(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.TailscaleEnabled = true
	client := &mockWhoIsClient{profile: &middleware.TailscaleUserProfile{LoginName: "alice@example.com"}}
	srv, err := New(cfg, db, testLogger(), WithTailscaleServer(&tailscale.Server{}), WithTailscaleClient(client))
	require.NoError(t, err)
	defer stopFixture(t, srv)
	public, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer public.Close()
	private, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer private.Close()
	srv.listen = func(string, string) (net.Listener, error) { return public, nil }
	srv.tailnetListen = func(string, string) (net.Listener, error) { return private, nil }
	done := make(chan error, 1)
	go func() { done <- srv.Start() }()
	browser := &http.Client{Timeout: 3 * time.Second}
	for _, ln := range []net.Listener{private, public} {
		for _, path := range []string{"/health", "/dashboard", "/api/urls"} {
			resp, err := browser.Get("http://" + ln.Addr().String() + path)
			require.NoError(t, err)
			_, err = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			require.NoError(t, err)
			want := http.StatusOK
			if ln == public && path != "/health" {
				want = http.StatusNotFound
			}
			require.Equal(t, want, resp.StatusCode, path)
		}
	}
	stopFixture(t, srv)
	require.ErrorIs(t, <-done, http.ErrServerClosed)
}
