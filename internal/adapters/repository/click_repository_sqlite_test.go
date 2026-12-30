package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/matt-riley/mjrwtf/internal/domain/click"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
	"github.com/matt-riley/mjrwtf/internal/migrations"
	"github.com/mattn/go-sqlite3"
	"github.com/pressly/goose/v3"
)

func TestSQLiteClickRepository_Record(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL to associate clicks with
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("failed to create URL: %v", err)
	}

	t.Run("successfully record click", func(t *testing.T) {
		c, err := click.NewClick(u.ID, "https://google.com", "US", "Mozilla/5.0")
		if err != nil {
			t.Fatalf("failed to create click: %v", err)
		}

		err = clickRepo.Record(context.Background(), c)
		if err != nil {
			t.Fatalf("Record() error = %v", err)
		}

		if c.ID == 0 {
			t.Error("Record() should set ID")
		}
	})

	t.Run("record click with empty optional fields", func(t *testing.T) {
		c, err := click.NewClick(u.ID, "", "", "")
		if err != nil {
			t.Fatalf("failed to create click: %v", err)
		}

		err = clickRepo.Record(context.Background(), c)
		if err != nil {
			t.Fatalf("Record() error = %v", err)
		}

		if c.ID == 0 {
			t.Error("Record() should set ID")
		}
	})
}

func TestSQLiteClickRepository_GetTotalClickCount(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	t.Run("no clicks returns 0", func(t *testing.T) {
		count, err := clickRepo.GetTotalClickCount(context.Background(), u.ID)
		if err != nil {
			t.Fatalf("GetTotalClickCount() error = %v", err)
		}

		if count != 0 {
			t.Errorf("GetTotalClickCount() = %d, want 0", count)
		}
	})

	t.Run("count multiple clicks", func(t *testing.T) {
		// Record 3 clicks
		for i := 0; i < 3; i++ {
			c, _ := click.NewClick(u.ID, "", "", "")
			if err := clickRepo.Record(context.Background(), c); err != nil {
				t.Fatalf("Record() error = %v", err)
			}
		}

		count, err := clickRepo.GetTotalClickCount(context.Background(), u.ID)
		if err != nil {
			t.Fatalf("GetTotalClickCount() error = %v", err)
		}

		if count != 3 {
			t.Errorf("GetTotalClickCount() = %d, want 3", count)
		}
	})
}

func TestSQLiteClickRepository_GetClicksByCountry(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Record clicks from different countries
	countries := []string{"US", "US", "GB", "US", "CA", "GB"}
	for _, country := range countries {
		c, _ := click.NewClick(u.ID, "", country, "")
		if err := clickRepo.Record(context.Background(), c); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}

	// Record a click with no country
	c, _ := click.NewClick(u.ID, "", "", "")
	if err := clickRepo.Record(context.Background(), c); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	t.Run("get clicks by country", func(t *testing.T) {
		results, err := clickRepo.GetClicksByCountry(context.Background(), u.ID)
		if err != nil {
			t.Fatalf("GetClicksByCountry() error = %v", err)
		}

		if len(results) != 3 {
			t.Errorf("GetClicksByCountry() returned %d countries, want 3", len(results))
		}

		if results["US"] != 3 {
			t.Errorf("GetClicksByCountry() US count = %d, want 3", results["US"])
		}
		if results["GB"] != 2 {
			t.Errorf("GetClicksByCountry() GB count = %d, want 2", results["GB"])
		}
		if results["CA"] != 1 {
			t.Errorf("GetClicksByCountry() CA count = %d, want 1", results["CA"])
		}
	})
}

func TestSQLiteClickRepository_GetStatsByURL(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Record clicks with various attributes
	clicks := []struct {
		referrer string
		country  string
	}{
		{"https://google.com", "US"},
		{"https://google.com", "US"},
		{"https://facebook.com", "GB"},
		{"https://google.com", "CA"},
		{"", "US"},
	}

	for _, c := range clicks {
		click, _ := click.NewClick(u.ID, c.referrer, c.country, "Mozilla/5.0")
		if err := clickRepo.Record(context.Background(), click); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}

	t.Run("get aggregate stats", func(t *testing.T) {
		stats, err := clickRepo.GetStatsByURL(context.Background(), u.ID)
		if err != nil {
			t.Fatalf("GetStatsByURL() error = %v", err)
		}

		if stats.URLID != u.ID {
			t.Errorf("GetStatsByURL() URLID = %d, want %d", stats.URLID, u.ID)
		}

		if stats.TotalCount != 5 {
			t.Errorf("GetStatsByURL() TotalCount = %d, want 5", stats.TotalCount)
		}

		// Check country counts
		if stats.ByCountry["US"] != 3 {
			t.Errorf("GetStatsByURL() ByCountry[US] = %d, want 3", stats.ByCountry["US"])
		}
		if stats.ByCountry["GB"] != 1 {
			t.Errorf("GetStatsByURL() ByCountry[GB] = %d, want 1", stats.ByCountry["GB"])
		}
		if stats.ByCountry["CA"] != 1 {
			t.Errorf("GetStatsByURL() ByCountry[CA] = %d, want 1", stats.ByCountry["CA"])
		}

		// Check referrer counts (empty referrer should not be included)
		if stats.ByReferrer["https://google.com"] != 3 {
			t.Errorf("GetStatsByURL() ByReferrer[google] = %d, want 3", stats.ByReferrer["https://google.com"])
		}
		if stats.ByReferrer["https://facebook.com"] != 1 {
			t.Errorf("GetStatsByURL() ByReferrer[facebook] = %d, want 1", stats.ByReferrer["https://facebook.com"])
		}

		// Check that we have date stats
		if len(stats.ByDate) == 0 {
			t.Error("GetStatsByURL() ByDate should not be empty")
		}
	})
}

func TestSQLiteClickRepository_GetStatsByURLAndTimeRange(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	now := time.Now()

	// Record clicks at different times
	c1, _ := click.NewClick(u.ID, "https://google.com", "US", "")
	c1.ClickedAt = now.Add(-2 * time.Hour)
	if err := clickRepo.Record(context.Background(), c1); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	c2, _ := click.NewClick(u.ID, "https://google.com", "GB", "")
	c2.ClickedAt = now.Add(-1 * time.Hour)
	if err := clickRepo.Record(context.Background(), c2); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	c3, _ := click.NewClick(u.ID, "https://facebook.com", "US", "")
	c3.ClickedAt = now.Add(-30 * time.Minute)
	if err := clickRepo.Record(context.Background(), c3); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	t.Run("get stats in time range", func(t *testing.T) {
		startTime := now.Add(-90 * time.Minute)
		endTime := now

		stats, err := clickRepo.GetStatsByURLAndTimeRange(context.Background(), u.ID, startTime, endTime)
		if err != nil {
			t.Fatalf("GetStatsByURLAndTimeRange() error = %v", err)
		}

		if stats.URLID != u.ID {
			t.Errorf("GetStatsByURLAndTimeRange() URLID = %d, want %d", stats.URLID, u.ID)
		}

		// Should only include c2 and c3 (within last 90 minutes)
		if stats.TotalCount != 2 {
			t.Errorf("GetStatsByURLAndTimeRange() TotalCount = %d, want 2", stats.TotalCount)
		}

		if stats.ByCountry["US"] != 1 {
			t.Errorf("GetStatsByURLAndTimeRange() ByCountry[US] = %d, want 1", stats.ByCountry["US"])
		}
		if stats.ByCountry["GB"] != 1 {
			t.Errorf("GetStatsByURLAndTimeRange() ByCountry[GB] = %d, want 1", stats.ByCountry["GB"])
		}

		if stats.ByReferrer["https://google.com"] != 1 {
			t.Errorf("GetStatsByURLAndTimeRange() ByReferrer[google] = %d, want 1", stats.ByReferrer["https://google.com"])
		}
		if stats.ByReferrer["https://facebook.com"] != 1 {
			t.Errorf("GetStatsByURLAndTimeRange() ByReferrer[facebook] = %d, want 1", stats.ByReferrer["https://facebook.com"])
		}
	})

	t.Run("no clicks in time range", func(t *testing.T) {
		startTime := now.Add(1 * time.Hour)
		endTime := now.Add(2 * time.Hour)

		stats, err := clickRepo.GetStatsByURLAndTimeRange(context.Background(), u.ID, startTime, endTime)
		if err != nil {
			t.Fatalf("GetStatsByURLAndTimeRange() error = %v", err)
		}

		if stats.TotalCount != 0 {
			t.Errorf("GetStatsByURLAndTimeRange() TotalCount = %d, want 0", stats.TotalCount)
		}
	})
}

func TestSQLiteClickRepository_ReferrerDomainExtraction(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	t.Run("referrer domain is stored correctly", func(t *testing.T) {
		testCases := []struct {
			referrer       string
			expectedDomain string
		}{
			{"https://google.com/search", "google.com"},
			{"https://www.reddit.com/r/golang", "www.reddit.com"},
			{"http://example.com", "example.com"},
			{"", ""},              // Direct navigation
			{"malformed-url", ""}, // Malformed URL
		}

		for _, tc := range testCases {
			c, err := click.NewClick(u.ID, tc.referrer, "US", "Mozilla/5.0")
			if err != nil {
				t.Fatalf("NewClick() error = %v", err)
			}

			if c.ReferrerDomain != tc.expectedDomain {
				t.Errorf("NewClick() ReferrerDomain = %q, want %q for referrer %q",
					c.ReferrerDomain, tc.expectedDomain, tc.referrer)
			}

			err = clickRepo.Record(context.Background(), c)
			if err != nil {
				t.Fatalf("Record() error = %v", err)
			}

			if c.ID == 0 {
				t.Error("Record() should set ID")
			}
		}
	})

	t.Run("stats aggregate by full referrer URL", func(t *testing.T) {
		// Record multiple clicks with different paths but same domain
		clicks := []string{
			"https://twitter.com/user1/status/123",
			"https://twitter.com/user2/status/456",
			"https://twitter.com/search?q=golang",
		}

		for _, ref := range clicks {
			c, _ := click.NewClick(u.ID, ref, "US", "Mozilla/5.0")
			if err := clickRepo.Record(context.Background(), c); err != nil {
				t.Fatalf("Record() error = %v", err)
			}
		}

		stats, err := clickRepo.GetStatsByURL(context.Background(), u.ID)
		if err != nil {
			t.Fatalf("GetStatsByURL() error = %v", err)
		}

		// Verify that we get stats for each unique full referrer URL
		// (not aggregated by domain)
		if stats.ByReferrer["https://twitter.com/user1/status/123"] != 1 {
			t.Errorf("Expected 1 click from twitter.com/user1/status/123")
		}
		if stats.ByReferrer["https://twitter.com/user2/status/456"] != 1 {
			t.Errorf("Expected 1 click from twitter.com/user2/status/456")
		}
		if stats.ByReferrer["https://twitter.com/search?q=golang"] != 1 {
			t.Errorf("Expected 1 click from twitter.com/search?q=golang")
		}
	})
}

func TestSQLiteClickRepository_Top10ReferrersLimit(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()

	urlRepo := NewSQLiteURLRepository(db)
	clickRepo := NewSQLiteClickRepository(db)

	// Create a URL
	u, _ := url.NewURL("test", "https://example.com", "testuser")
	if err := urlRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	t.Run("returns only top 10 referrers", func(t *testing.T) {
		// Create 15 different referrers with different click counts
		referrers := []struct {
			url   string
			count int
		}{
			{"https://google.com", 15},
			{"https://facebook.com", 14},
			{"https://twitter.com", 13},
			{"https://reddit.com", 12},
			{"https://linkedin.com", 11},
			{"https://instagram.com", 10},
			{"https://tiktok.com", 9},
			{"https://youtube.com", 8},
			{"https://pinterest.com", 7},
			{"https://tumblr.com", 6},
			{"https://snapchat.com", 5}, // Should not appear (rank 11)
			{"https://whatsapp.com", 4}, // Should not appear (rank 12)
			{"https://telegram.com", 3}, // Should not appear (rank 13)
			{"https://discord.com", 2},  // Should not appear (rank 14)
			{"https://slack.com", 1},    // Should not appear (rank 15)
		}

		// Record clicks
		for _, ref := range referrers {
			for i := 0; i < ref.count; i++ {
				c, _ := click.NewClick(u.ID, ref.url, "US", "Mozilla/5.0")
				if err := clickRepo.Record(context.Background(), c); err != nil {
					t.Fatalf("Record() error = %v", err)
				}
			}
		}

		// A click without a referrer contributes to the total only.
		direct, err := click.NewClick(u.ID, "", "US", "Mozilla/5.0")
		if err != nil {
			t.Fatal(err)
		}
		if err = clickRepo.Record(context.Background(), direct); err != nil {
			t.Fatal(err)
		}
		ranged, err := clickRepo.GetStatsByURLAndTimeRange(context.Background(), u.ID, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		total := int64(0)
		for _, count := range ranged.ByReferrer {
			total += count
		}
		if len(ranged.ByReferrer) != 10 || total >= ranged.TotalCount {
			t.Errorf("ranged referrers = %v, total = %d, clicks = %d", ranged.ByReferrer, total, ranged.TotalCount)
		}
		stats, err := clickRepo.GetStatsByURL(context.Background(), u.ID)
		if err != nil {
			t.Fatal(err)
		}
		total = 0
		for _, count := range stats.ByReferrer {
			total += count
		}
		if total >= stats.TotalCount {
			t.Errorf("referrer total %d should be below click count %d", total, stats.TotalCount)
		}

		// Should only return top 10 referrers
		if len(stats.ByReferrer) != 10 {
			t.Errorf("GetStatsByURL() returned %d referrers, want 10", len(stats.ByReferrer))
		}

		// Verify top 10 are present
		expectedTop10 := []string{
			"https://google.com",
			"https://facebook.com",
			"https://twitter.com",
			"https://reddit.com",
			"https://linkedin.com",
			"https://instagram.com",
			"https://tiktok.com",
			"https://youtube.com",
			"https://pinterest.com",
			"https://tumblr.com",
		}

		for _, ref := range expectedTop10 {
			if _, exists := stats.ByReferrer[ref]; !exists {
				t.Errorf("Expected referrer %s to be in top 10", ref)
			}
		}

		// Verify bottom 5 are not present
		notExpected := []string{
			"https://snapchat.com",
			"https://whatsapp.com",
			"https://telegram.com",
			"https://discord.com",
			"https://slack.com",
		}

		for _, ref := range notExpected {
			if _, exists := stats.ByReferrer[ref]; exists {
				t.Errorf("Expected referrer %s to NOT be in top 10", ref)
			}
		}
	})
}

func TestSQLiteClickRepository_EquivalentWindowsFromVersion3(t *testing.T) {
	db, cleanup := setupSQLiteTestDB(t)
	defer cleanup()
	ctx := t.Context()
	if err := goose.DownTo(db, migrations.SQLiteDir, 3); err != nil {
		t.Fatal(err)
	}
	u, _ := url.NewURL("test", "https://example.com", "owner")
	if err := db.QueryRowContext(ctx, "INSERT INTO urls(short_code,original_url,created_by) VALUES(?,?,?) RETURNING id", u.ShortCode, u.OriginalURL, u.CreatedBy).Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	repo := NewSQLiteClickRepository(db)
	start := time.Date(2026, 3, 1, 0, 0, 0, 123456789, time.UTC)
	end := start.Add(time.Hour)
	east := time.FixedZone("east", 2*3600)
	west := time.FixedZone("west", -5*3600)
	for _, instant := range []time.Time{start.Add(-time.Nanosecond), start.In(west), end.In(east), end.Add(time.Nanosecond)} {
		if _, err := db.ExecContext(ctx, "INSERT INTO clicks(url_id,clicked_at,country,referrer) VALUES(?,?,'GB','example')", u.ID, instant); err != nil {
			t.Fatal(err)
		}
	}
	if err := goose.Up(db, migrations.SQLiteDir); err != nil {
		t.Fatal(err)
	}
	if err := repo.Record(ctx, &click.Click{URLID: u.ID, ClickedAt: start.Add(time.Minute).In(west), Country: "GB", Referrer: "example"}); err != nil {
		t.Fatal(err)
	}
	for _, zone := range []*time.Location{time.UTC, east, west} {
		stats, err := repo.GetStatsByURLAndTimeRange(ctx, u.ID, start.In(zone), end.In(zone))
		if err != nil {
			t.Fatal(err)
		}
		if stats.TotalCount != 3 || stats.ByCountry["GB"] != 3 || stats.ByReferrer["example"] != 3 {
			t.Errorf("%s: got %+v, want three matching clicks", zone, stats)
		}
	}
}

func TestSQLiteClickRepository_AnalyticsSnapshot(t *testing.T) {
	for _, ranged := range []bool{false, true} {
		name := "all time"
		if ranged {
			name = "range"
		}
		t.Run(name, func(t *testing.T) {
			db, cleanup := setupSQLiteTestDB(t)
			defer cleanup()
			ctx := t.Context()
			var path string
			var seq int
			var schema string
			if err := db.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &schema, &path); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
				t.Fatal(err)
			}
			writer, openErr := sql.Open("sqlite3", path)
			if openErr != nil {
				t.Fatal(openErr)
			}
			defer writer.Close()
			u, _ := url.NewURL("test", "https://example.com", "owner")
			if err := NewSQLiteURLRepository(db).Create(ctx, u); err != nil {
				t.Fatal(err)
			}
			repo := NewSQLiteClickRepository(db)
			event := &click.Click{URLID: u.ID, ClickedAt: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC), Country: "GB", Referrer: "example"}
			if err := repo.Record(ctx, event); err != nil {
				t.Fatal(err)
			}
			read := func(ctx context.Context) (*click.Stats, error) {
				if !ranged {
					return repo.GetStatsByURL(ctx, u.ID)
				}
				stats, err := repo.GetStatsByURLAndTimeRange(ctx, u.ID, event.ClickedAt.Add(-time.Hour), event.ClickedAt.Add(time.Hour))
				if err != nil {
					return nil, err
				}
				return &click.Stats{TotalCount: stats.TotalCount, ByCountry: stats.ByCountry, ByReferrer: stats.ByReferrer}, nil
			}
			// SQLite authorizes the country query after the total has been read.
			var inserted, deny bool
			var writeErr error
			conn, connErr := db.Conn(ctx)
			if connErr != nil {
				t.Fatal(connErr)
			}
			if err := conn.Raw(func(raw any) error {
				sqlite, ok := raw.(*sqlite3.SQLiteConn)
				if !ok {
					return errors.New("expected SQLite connection")
				}
				sqlite.RegisterAuthorizer(func(op int, table, column, _ string) int {
					if op == sqlite3.SQLITE_READ && table == "clicks" && column == "country" {
						if deny {
							return sqlite3.SQLITE_DENY
						}
						if !inserted {
							inserted = true
							writeErr = NewSQLiteClickRepository(writer).Record(ctx, event)
						}
					}
					return sqlite3.SQLITE_OK
				})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			stats, readErr := read(ctx)
			if readErr != nil || !inserted || writeErr != nil {
				t.Fatalf("read: %v, inserted: %t, write: %v", readErr, inserted, writeErr)
			}
			if stats.TotalCount != 1 || stats.ByCountry["GB"] != 1 || stats.ByReferrer["example"] != 1 || (!ranged && stats.ByDate["2026-03-01"] != 1) {
				t.Fatalf("inconsistent snapshot: %+v", stats)
			}
			deny = true
			if _, err := read(ctx); err == nil {
				t.Fatal("expected query error")
			}
			deny = false
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := read(canceled); !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			retry, stop := context.WithTimeout(ctx, time.Second)
			defer stop()
			stats, readErr = read(retry)
			if readErr != nil || stats.TotalCount != 2 {
				t.Fatalf("retry: %+v, %v", stats, readErr)
			}
		})
	}
}
