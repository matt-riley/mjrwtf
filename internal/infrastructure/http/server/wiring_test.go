package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/http/middleware"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/tailscale"
	"github.com/mattn/go-sqlite3"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
)

func TestWiringSessionLifecycle(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.SecureCookies = true
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)

	post := func(path string, cookie *http.Cookie) *http.Cookie {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("auth_token=test-token"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		srv.router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusSeeOther, rec.Code)
		cookies := rec.Result().Cookies()
		require.Len(t, cookies, 1)
		require.Equal(t, middleware.SessionCookieName, cookies[0].Name)
		require.True(t, cookies[0].Secure)
		return cookies[0]
	}
	dashboard := func(cookie *http.Cookie, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		srv.router.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code)
	}
	first := post("/login", nil)
	dashboard(first, http.StatusOK)
	second := post("/login", first)
	dashboard(first, http.StatusSeeOther)
	dashboard(second, http.StatusOK)
	require.Negative(t, post("/logout", second).MaxAge)
	dashboard(second, http.StatusSeeOther)
}

func TestWiringPublicRedirectLimit(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	cfg := testConfig()
	cfg.RedirectRateLimitPerMinute = 1
	srv, err := New(cfg, db, testLogger(), WithTailscaleServer(&tailscale.Server{}), WithTailscaleClient(&mockWhoIsClient{}))
	require.NoError(t, err)
	defer stopFixture(t, srv)
	for _, want := range []int{http.StatusNotFound, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		srv.httpServer.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
		require.Equal(t, want, rec.Code)
	}
}

func TestWiringClickCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := setupTestDB(t)
		defer db.Close()
		cfg := testConfig()
		cfg.RedirectClickWorkers = 2
		cfg.RedirectClickQueueSize = 3
		srv, err := New(cfg, db, testLogger())
		require.NoError(t, err)
		defer stopFixture(t, srv)
		link, err := url.NewURL("probe", "https://example.com", "user")
		require.NoError(t, err)
		require.NoError(t, repository.NewSQLiteURLRepository(db).Create(t.Context(), link))

		// Hold both workers after their first write, then fill the queue.
		release := make(chan struct{})
		defer close(release)
		srv.redirectUseCase.WithClickCallback(func() { <-release })
		for range 6 {
			_, err := srv.redirectUseCase.Execute(t.Context(), application.RedirectRequest{ShortCode: "probe"})
			require.NoError(t, err)
			synctest.Wait()
		}
		require.EqualValues(t, 3, testutil.ToFloat64(srv.metrics.RedirectClickQueueDepth))
		require.EqualValues(t, 1, testutil.ToFloat64(srv.metrics.RedirectClickDroppedTotal))
	})
}

// Observe contexts at the SQL driver boundary while still using real SQLite.
type probeConnector struct {
	probe func(context.Context)
}

func (c *probeConnector) Driver() driver.Driver { return &sqlite3.SQLiteDriver{} }

func (c *probeConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.Driver().Open(":memory:")
	if err != nil {
		return nil, err
	}
	sqlite, ok := conn.(*sqlite3.SQLiteConn)
	if !ok {
		_ = conn.Close()
		return nil, driver.ErrBadConn
	}
	return &probeConn{SQLiteConn: sqlite, connector: c}, nil
}

type probeConn struct {
	*sqlite3.SQLiteConn
	connector *probeConnector
}

func (c *probeConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.connector.probe != nil {
		c.connector.probe(ctx)
	}
	return c.SQLiteConn.QueryContext(ctx, query, args)
}

func (c *probeConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.connector.probe != nil {
		c.connector.probe(ctx)
	}
	return c.SQLiteConn.ExecContext(ctx, query, args)
}

func TestWiringRepositoryDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		connector := &probeConnector{}
		db := sql.OpenDB(connector)
		defer db.Close()
		migrateTestDB(t, db)
		link, err := url.NewURL("probe", "https://example.com", "user")
		require.NoError(t, err)
		require.NoError(t, repository.NewSQLiteURLRepository(db).Create(t.Context(), link))
		cfg := testConfig()
		cfg.DBTimeout = 7 * time.Second
		cfg.URLStatusCheckerEnabled = true
		srv, err := New(cfg, db, testLogger())
		require.NoError(t, err)
		defer stopFixture(t, srv)

		synctest.Wait()
		var deadlines []time.Duration
		connector.probe = func(ctx context.Context) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Error("database operation has no deadline")
			}
			deadlines = append(deadlines, time.Until(deadline))
		}
		_, err = srv.redirectUseCase.Execute(t.Context(), application.RedirectRequest{ShortCode: "probe"})
		require.NoError(t, err)
		synctest.Wait()
		// Redirect uses the URL, status and click repositories, in that order.
		require.Equal(t, []time.Duration{7 * time.Second, 7 * time.Second, 7 * time.Second}, deadlines)
	})
}

type idleListener struct {
	closed chan struct{}
	once   sync.Once
}

func (l *idleListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *idleListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (*idleListener) Addr() net.Addr { return &net.TCPAddr{} }

func TestWiringCheckerLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		connector := &probeConnector{}
		db := sql.OpenDB(connector)
		defer db.Close()
		migrateTestDB(t, db)
		cfg := testConfig()
		cfg.URLStatusCheckerEnabled = true
		cfg.DBTimeout = 7 * time.Second
		srv, err := New(cfg, db, testLogger())
		require.NoError(t, err)
		release := make(chan struct{})
		synctest.Wait()
		var started bool
		connector.probe = func(ctx context.Context) {
			started = true
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) != cfg.DBTimeout {
				t.Error("status query did not receive the configured database deadline")
			}
			<-release
		}
		srv.listen = func(string, string) (net.Listener, error) {
			return &idleListener{closed: make(chan struct{})}, nil
		}
		served := make(chan error, 1)
		go func() { served <- srv.Start() }()
		synctest.Wait()
		if !started {
			t.Error("server did not start the enabled checker")
		}

		stopped := make(chan error, 1)
		go func() { stopped <- srv.Shutdown(t.Context()) }()
		synctest.Wait()
		if len(stopped) != 0 {
			t.Error("shutdown returned before the blocked checker finished")
		}
		close(release)
		require.NoError(t, <-stopped)
		require.ErrorIs(t, <-served, http.ErrServerClosed)
	})
}
