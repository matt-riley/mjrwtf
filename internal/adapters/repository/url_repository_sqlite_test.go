package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/migrations"
	"github.com/pressly/goose/v3"
)

func setupSQLiteTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()

	// Create temporary directory for test database
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	// Open database connection
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}

	// Limit to 1 connection to prevent SQLITE_BUSY errors during concurrent operations
	db.SetMaxOpenConns(1)

	// Enable foreign keys
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	if err != nil {
		t.Fatalf("failed to enable foreign keys: %v", err)
	}

	// Run migrations
	goose.SetBaseFS(migrations.SQLiteMigrations)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("failed to set dialect: %v", err)
	}

	if err := goose.Up(db, migrations.SQLiteDir); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	// Return cleanup function
	cleanup := func() {
		db.Close()
		os.RemoveAll(tmpDir)
	}

	return db, cleanup
}

func TestSQLiteURLRepository_Create(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	t.Run("successfully create URL", func(t *testing.T) {
		u, err := url.NewURL("test123", "https://example.com", "testuser")
		if err != nil {
			t.Fatalf("failed to create URL: %v", err)
		}

		err = repo.Create(context.Background(), u)
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		if u.ID == 0 {
			t.Error("Create() should set ID")
		}
	})

	t.Run("duplicate short code returns error", func(t *testing.T) {
		u1, _ := url.NewURL("duplicate", "https://example.com", "testuser")
		err := repo.Create(context.Background(), u1)
		if err != nil {
			t.Fatalf("first Create() error = %v", err)
		}

		u2, _ := url.NewURL("duplicate", "https://example2.com", "testuser")
		err = repo.Create(context.Background(), u2)
		if err != url.ErrDuplicateShortCode {
			t.Errorf("Create() with duplicate short code error = %v, want %v", err, url.ErrDuplicateShortCode)
		}
	})
}

func TestSQLiteURLRepository_FindByShortCode(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	t.Run("find existing URL", func(t *testing.T) {
		u, _ := url.NewURL("findme", "https://example.com", "testuser")
		err := repo.Create(context.Background(), u)
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		found, err := repo.FindByShortCode(context.Background(), "findme")
		if err != nil {
			t.Fatalf("FindByShortCode() error = %v", err)
		}

		if found.ShortCode != u.ShortCode {
			t.Errorf("FindByShortCode() ShortCode = %v, want %v", found.ShortCode, u.ShortCode)
		}
		if found.OriginalURL != u.OriginalURL {
			t.Errorf("FindByShortCode() OriginalURL = %v, want %v", found.OriginalURL, u.OriginalURL)
		}
		if found.CreatedBy != u.CreatedBy {
			t.Errorf("FindByShortCode() CreatedBy = %v, want %v", found.CreatedBy, u.CreatedBy)
		}
	})

	t.Run("URL not found returns error", func(t *testing.T) {
		_, err := repo.FindByShortCode(context.Background(), "notfound")
		if err != url.ErrURLNotFound {
			t.Errorf("FindByShortCode() error = %v, want %v", err, url.ErrURLNotFound)
		}
	})
}

func TestSQLiteURLRepository_Delete(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	t.Run("delete existing URL", func(t *testing.T) {
		u, _ := url.NewURL("deleteme", "https://example.com", "testuser")
		err := repo.Create(context.Background(), u)
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}

		err = repo.Delete(context.Background(), "deleteme")
		if err != nil {
			t.Fatalf("Delete() error = %v", err)
		}

		// Verify it's deleted
		_, err = repo.FindByShortCode(context.Background(), "deleteme")
		if err != url.ErrURLNotFound {
			t.Errorf("After Delete(), FindByShortCode() error = %v, want %v", err, url.ErrURLNotFound)
		}
	})

	t.Run("delete non-existent URL succeeds", func(t *testing.T) {
		// SQLite DELETE with no matching rows succeeds without error
		err := repo.Delete(context.Background(), "nonexistent")
		if err != nil {
			t.Errorf("Delete() non-existent error = %v, want nil", err)
		}
	})
}

func TestSQLiteURLRepository_List(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	// Create test data
	urls := []struct {
		shortCode string
		createdBy string
	}{
		{"url1", "user1"},
		{"url2", "user1"},
		{"url3", "user2"},
		{"url4", "user1"},
	}

	for _, u := range urls {
		url, _ := url.NewURL(u.shortCode, fmt.Sprintf("https://example.com/%s", u.shortCode), u.createdBy)
		if err := repo.Create(context.Background(), url); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		time.Sleep(10 * time.Millisecond) // Ensure different timestamps
	}

	t.Run("list all URLs", func(t *testing.T) {
		results, err := repo.List(context.Background(), "", 0, 0)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}

		if len(results) != 4 {
			t.Errorf("List() returned %d URLs, want 4", len(results))
		}

		// Should be ordered by created_at DESC
		if results[0].ShortCode != "url4" {
			t.Errorf("List() first URL = %v, want url4", results[0].ShortCode)
		}
	})

	t.Run("list by created_by", func(t *testing.T) {
		results, err := repo.List(context.Background(), "user1", 0, 0)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}

		if len(results) != 3 {
			t.Errorf("List() returned %d URLs, want 3", len(results))
		}

		for _, u := range results {
			if u.CreatedBy != "user1" {
				t.Errorf("List() returned URL with CreatedBy = %v, want user1", u.CreatedBy)
			}
		}
	})

	t.Run("list with limit", func(t *testing.T) {
		results, err := repo.List(context.Background(), "", 2, 0)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}

		if len(results) != 2 {
			t.Errorf("List() with limit=2 returned %d URLs, want 2", len(results))
		}
	})

	t.Run("list with offset", func(t *testing.T) {
		results, err := repo.List(context.Background(), "", 2, 2)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}

		if len(results) != 2 {
			t.Errorf("List() with offset=2 returned %d URLs, want 2", len(results))
		}

		// Should skip the first 2 (url4, url3) and return url2, url1
		if results[0].ShortCode != "url2" {
			t.Errorf("List() with offset=2 first URL = %v, want url2", results[0].ShortCode)
		}
	})
}

func TestSQLiteURLRepository_ListByCreatedByAndTimeRange(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	now := time.Now()

	// Create URLs at different times
	u1, _ := url.NewURL("time1", "https://example.com/1", "user1")
	u1.CreatedAt = now.Add(-2 * time.Hour)
	if err := repo.Create(context.Background(), u1); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	u2, _ := url.NewURL("time2", "https://example.com/2", "user1")
	u2.CreatedAt = now.Add(-1 * time.Hour)
	if err := repo.Create(context.Background(), u2); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	u3, _ := url.NewURL("time3", "https://example.com/3", "user2")
	u3.CreatedAt = now.Add(-30 * time.Minute)
	if err := repo.Create(context.Background(), u3); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	t.Run("filter by user and time range", func(t *testing.T) {
		startTime := now.Add(-90 * time.Minute)
		endTime := now

		results, err := repo.ListByCreatedByAndTimeRange(context.Background(), "user1", startTime, endTime)
		if err != nil {
			t.Fatalf("ListByCreatedByAndTimeRange() error = %v", err)
		}

		if len(results) != 1 {
			t.Errorf("ListByCreatedByAndTimeRange() returned %d URLs, want 1", len(results))
		}

		if len(results) > 0 && results[0].ShortCode != "time2" {
			t.Errorf("ListByCreatedByAndTimeRange() returned %v, want time2", results[0].ShortCode)
		}
	})

	t.Run("no URLs in time range", func(t *testing.T) {
		startTime := now.Add(1 * time.Hour)
		endTime := now.Add(2 * time.Hour)

		results, err := repo.ListByCreatedByAndTimeRange(context.Background(), "user1", startTime, endTime)
		if err != nil {
			t.Fatalf("ListByCreatedByAndTimeRange() error = %v", err)
		}

		if len(results) != 0 {
			t.Errorf("ListByCreatedByAndTimeRange() returned %d URLs, want 0", len(results))
		}
	})
}

func TestSQLiteURLRepository_Count(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	repo := NewSQLiteURLRepository(db)

	t.Run("count zero URLs", func(t *testing.T) {
		count, err := repo.Count(context.Background(), "user1")
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}

		if count != 0 {
			t.Errorf("Count() = %d, want 0", count)
		}
	})

	// Create test URLs
	u1, _ := url.NewURL("count1", "https://example.com/1", "user1")
	if err := repo.Create(context.Background(), u1); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	u2, _ := url.NewURL("count2", "https://example.com/2", "user1")
	if err := repo.Create(context.Background(), u2); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	u3, _ := url.NewURL("count3", "https://example.com/3", "user2")
	if err := repo.Create(context.Background(), u3); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	u4, _ := url.NewURL("count4", "https://example.com/4", "user1")
	if err := repo.Create(context.Background(), u4); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	t.Run("count all URLs", func(t *testing.T) {
		count, err := repo.Count(context.Background(), "")
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}

		if count != 4 {
			t.Errorf("Count() = %d, want 4", count)
		}
	})

	t.Run("count URLs by user", func(t *testing.T) {
		count, err := repo.Count(context.Background(), "user1")
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}

		if count != 3 {
			t.Errorf("Count() for user1 = %d, want 3", count)
		}

		count2, err := repo.Count(context.Background(), "user2")
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}

		if count2 != 1 {
			t.Errorf("Count() for user2 = %d, want 1", count2)
		}
	})

	t.Run("count for non-existent user", func(t *testing.T) {
		count, err := repo.Count(context.Background(), "nonexistent")
		if err != nil {
			t.Fatalf("Count() error = %v", err)
		}

		if count != 0 {
			t.Errorf("Count() for nonexistent user = %d, want 0", count)
		}
	})
}

func TestSQLiteURLRepository_MixedOffsets(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()
	ctx := t.Context()
	if err := goose.DownTo(db, migrations.SQLiteDir, 4); err != nil {
		t.Fatal(err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO urls(short_code,original_url,created_by,created_at) VALUES
 ('first','https://example.com','owner','2026-10-25 01:50:00+01:00'),
 ('second','https://example.com','owner','2026-10-25 01:10:00+00:00'),
 ('third','https://example.com','owner','2026-10-25 01:30:00+00:00'),
 ('fourth','https://example.com','owner','2026-10-25 02:30:00+01:00'),
 ('fifth','https://example.com','owner','2026-10-25 01:30:00.000000001Z')`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewSQLiteURLRepository(db)
	for range 2 {
		if err := goose.Up(db, migrations.SQLiteDir); err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"", "owner"} {
			for offset, want := range []string{"fifth", "fourth", "third", "second", "first"} {
				got, err := repo.List(ctx, owner, 1, offset)
				if err != nil || len(got) != 1 || got[0].ShortCode != want {
					t.Fatalf("owner %q offset %d: got %+v, %v, want %s", owner, offset, got, err, want)
				}
			}
		}
		instant := time.Date(2026, 10, 25, 2, 30, 0, 0, time.FixedZone("east", 3600))
		got, err := repo.ListByCreatedByAndTimeRange(ctx, "owner", instant, instant)
		if err != nil || len(got) != 2 || got[0].ShortCode != "fourth" || got[1].ShortCode != "third" {
			t.Fatalf("exact instant: %+v, %v", got, err)
		}
		if err := goose.DownTo(db, migrations.SQLiteDir, 4); err != nil {
			t.Fatal(err)
		}
	}
	if err := goose.Up(db, migrations.SQLiteDir); err != nil {
		t.Fatal(err)
	}
	u := &url.URL{ShortCode: "new", OriginalURL: "https://example.com", CreatedBy: "owner", CreatedAt: time.Date(2026, 10, 25, 2, 30, 0, 0, time.FixedZone("east", 3600))}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := db.QueryRowContext(ctx, "SELECT CAST(created_at AS TEXT) FROM urls WHERE id=?", u.ID).Scan(&stored); err != nil || stored != "2026-10-25 01:30:00+00:00" {
		t.Fatalf("stored %q, %v", stored, err)
	}
}

func TestSQLiteMigrationRoundTrip(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()
	ctx := t.Context()
	for _, stmt := range []string{
		"INSERT INTO urls(short_code,original_url,created_by) VALUES ('link','https://example.com','owner')",
		"INSERT INTO clicks(url_id,referrer_domain) VALUES (1,'example.com')",
		"INSERT INTO url_status(url_id) VALUES (1)",
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := goose.Reset(db, migrations.SQLiteDir); err != nil {
		t.Fatal(err)
	}
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE name IN ('urls','clicks','url_status')").Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("remaining tables %d, %v", tables, err)
	}
	if err := goose.Up(db, migrations.SQLiteDir); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSQLiteURLRepository(db).List(ctx, "", 1, 0); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteURLRepository_DeletionDuringRollback(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()
	ctx := t.Context()
	repo := NewSQLiteURLRepository(db)
	old, oldErr := url.NewURL("same", "https://example.com", "owner")
	if oldErr != nil {
		t.Fatal(oldErr)
	}
	if err := repo.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO clicks(url_id) VALUES (1); INSERT INTO url_status(url_id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteByID(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if err := NewSQLiteClickRepository(db).Record(ctx, &click.Click{URLID: old.ID, ClickedAt: time.Now()}); err == nil {
		t.Fatal("late click accepted")
	}
	if count, err := repo.Count(ctx, "owner"); err != nil || count != 0 {
		t.Fatalf("pending URL count %d, %v", count, err)
	}
	if due, err := NewSQLiteURLStatusRepository(db).ListDueForStatusCheck(ctx, time.Now(), time.Now(), 10); err != nil || len(due) != 0 {
		t.Fatalf("pending URL selected for checking: %v, %v", due, err)
	}
	replacement, replacementErr := url.NewURL("same", "https://replacement.example", "other")
	if replacementErr != nil {
		t.Fatal(replacementErr)
	}
	if err := repo.Create(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteByID(ctx, old.ID); err != url.ErrURLNotFound {
		t.Fatalf("stale delete: %v", err)
	}
	if err := goose.DownTo(db, migrations.SQLiteDir, 4); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, migrations.SQLiteDir); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindByShortCode(ctx, "same")
	if err != nil || got.ID != replacement.ID {
		t.Fatalf("replacement: %+v, %v", got, err)
	}
	var remaining int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT COUNT(*) FROM urls WHERE id=1)+(SELECT COUNT(*) FROM clicks)+(SELECT COUNT(*) FROM url_status)").Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("remaining rows %d, %v", remaining, err)
	}
}
