package server

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/infrastructure/database"
	"github.com/matt-riley/mjrwtf/internal/migrations"
	"github.com/mattn/go-sqlite3"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func fileDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", database.NormalizeSQLiteDSN(t.TempDir()+"/test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	db.SetMaxOpenConns(1)
	goose.SetBaseFS(migrations.SQLiteMigrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.Up(db, migrations.SQLiteDir))
	_, err = db.Exec("INSERT INTO urls(short_code,original_url,created_by) VALUES ('popular','https://example.com','authenticated-user'),('fast','https://example.com','authenticated-user')")
	require.NoError(t, err)
	return db
}

func TestRedirectDuringAnalytics(t *testing.T) {
	db := fileDatabase(t)
	srv, err := New(testConfig(), db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	require.NotNil(t, srv.analyticsDB)
	conn, err := srv.analyticsDB.Conn(t.Context())
	require.NoError(t, err)
	var once sync.Once
	require.NoError(t, conn.Raw(func(raw any) error {
		sqlite, ok := raw.(*sqlite3.SQLiteConn)
		if !ok {
			t.Fatal("expected SQLite connection")
		}
		sqlite.RegisterAuthorizer(func(op int, table, column, _ string) int {
			if op == sqlite3.SQLITE_READ && table == "clicks" && column == "country" {
				once.Do(func() { close(entered); <-release })
			}
			return sqlite3.SQLITE_OK
		})
		return nil
	}))
	require.NoError(t, conn.Close())
	done := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodGet, "/api/urls/popular/analytics", nil)
		req.Header.Set("Authorization", "Bearer test-token")
		w := httptest.NewRecorder()
		srv.Router().ServeHTTP(w, req)
		done <- w.Code
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("analytics did not start")
	}
	redirected := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		srv.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/fast", nil))
		redirected <- w.Code
	}()
	select {
	case code := <-redirected:
		require.Equal(t, http.StatusFound, code)
	case <-time.After(time.Second):
		t.Fatal("redirect blocked on analytics")
	}
	// Writes to the same WAL database must progress during the snapshot, too.
	urls := repository.NewSQLiteURLRepository(db)
	clicks := repository.NewSQLiteClickRepositoryWithReader(db, srv.analyticsDB)
	var workers sync.WaitGroup
	for i := range 10 {
		workers.Go(func() {
			link := &url.URL{ShortCode: fmt.Sprintf("link%d", i), OriginalURL: "https://example.com", CreatedBy: "owner", CreatedAt: time.Now()}
			if err := urls.Create(t.Context(), link); err != nil {
				t.Error(err)
				return
			}
			if err := clicks.Record(t.Context(), &click.Click{URLID: link.ID, ClickedAt: time.Now()}); err != nil {
				t.Error(err)
				return
			}
			if err := urls.DeleteByID(t.Context(), link.ID); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	unblock()
	require.Equal(t, http.StatusOK, <-done)
}

func TestDeleteResumesAfterRestart(t *testing.T) {
	db := fileDatabase(t)
	ctx := t.Context()
	_, err := db.ExecContext(ctx, `INSERT INTO url_status(url_id) VALUES (1);
 WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<3000)
 INSERT INTO clicks(id,url_id,clicked_at) SELECT i,1,'2026-01-01 00:00:00' FROM n;
 CREATE TRIGGER interrupt_cleanup BEFORE DELETE ON clicks WHEN OLD.id>1000
 BEGIN SELECT RAISE(ABORT,'interrupted'); END;`)
	require.NoError(t, err)
	cfg := testConfig()
	cfg.DBTimeout = 200 * time.Millisecond
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	req := httptest.NewRequest(http.MethodDelete, "/api/urls/popular", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()
	srv.Router().ServeHTTP(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	w = httptest.NewRecorder()
	srv.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/popular", nil))
	require.Equal(t, http.StatusNotFound, w.Code)
	require.Eventually(t, func() bool {
		var clicks int
		return db.QueryRowContext(ctx, "SELECT COUNT(*) FROM clicks WHERE url_id=1").Scan(&clicks) == nil && clicks == 2000
	}, time.Second, time.Millisecond)
	stopFixture(t, srv)
	_, err = db.ExecContext(ctx, "DROP TRIGGER interrupt_cleanup")
	require.NoError(t, err)
	// A replacement may reuse the code while the old URL is pending cleanup.
	_, err = db.ExecContext(ctx, "INSERT INTO urls(short_code,original_url,created_by) VALUES ('popular','https://new.example.com','other')")
	require.NoError(t, err)
	restarted, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, restarted)
	require.Eventually(t, func() bool {
		var remaining int
		return db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM urls WHERE id=1)+(SELECT COUNT(*) FROM url_status WHERE url_id=1)+(SELECT COUNT(*) FROM clicks WHERE url_id=1)").Scan(&remaining) == nil && remaining == 0
	}, time.Second, time.Millisecond)
	w = httptest.NewRecorder()
	restarted.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/popular", nil))
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "https://new.example.com", w.Header().Get("Location"))
}

func TestDeleteAcrossTimeouts(t *testing.T) {
	db := fileDatabase(t)
	ctx := t.Context()
	conn, err := db.Conn(ctx)
	require.NoError(t, err)
	require.NoError(t, conn.Raw(func(raw any) error {
		sqlite, ok := raw.(*sqlite3.SQLiteConn)
		if !ok {
			t.Fatal("expected SQLite connection")
		}
		return sqlite.RegisterFunc("slow_batch", func() int { time.Sleep(100 * time.Millisecond); return 1 }, false)
	}))
	require.NoError(t, conn.Close())
	_, err = db.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<4000)
 INSERT INTO clicks(id,url_id,clicked_at) SELECT i,1,'2026-01-01 00:00:00' FROM n;
 CREATE TRIGGER slow_cleanup BEFORE DELETE ON clicks WHEN OLD.id%1000=1
 BEGIN SELECT slow_batch(); END;`)
	require.NoError(t, err)
	cfg := testConfig()
	cfg.DBTimeout = 300 * time.Millisecond
	srv, err := New(cfg, db, testLogger())
	require.NoError(t, err)
	defer stopFixture(t, srv)
	req := httptest.NewRequest(http.MethodDelete, "/api/urls/popular", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	w := httptest.NewRecorder()
	start := time.Now()
	srv.Router().ServeHTTP(w, req)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Eventually(t, func() bool {
		var remaining int
		return db.QueryRowContext(ctx, "SELECT COUNT(*) FROM urls WHERE id=1").Scan(&remaining) == nil && remaining == 0
	}, 3*time.Second, time.Millisecond)
	require.Greater(t, time.Since(start), cfg.DBTimeout)
}
