package server

import (
	"errors"
	"testing"

	"github.com/matt-riley/mjrwtf/internal/adapters/repository"
	"github.com/matt-riley/mjrwtf/internal/application"
	"github.com/mattn/go-sqlite3"
)

func TestListURLClickCounts(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	ctx := t.Context()
	for _, query := range []string{
		`WITH RECURSIVE seq(id) AS (SELECT 1 UNION ALL SELECT id+1 FROM seq WHERE id < 101)
 INSERT INTO urls(id,short_code, original_url, created_at,created_by)
 SELECT id, 'test'||id, 'https://example.com',datetime('2026-03-01','+'||id||' seconds'),
 CASE WHEN id=101 THEN 'other' ELSE 'owner' END FROM seq`,
		"INSERT INTO clicks(url_id) VALUES(100),(100),(101)",
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	countQueries := 0
	conn, connErr := db.Conn(ctx)
	if connErr != nil {
		t.Fatal(connErr)
	}
	if err := conn.Raw(func(raw any) error {
		sqlite, ok := raw.(*sqlite3.SQLiteConn)
		if !ok {
			return errors.New("expected SQLite connection")
		}
		sqlite.RegisterAuthorizer(func(op int, _, column, _ string) int {
			if op == sqlite3.SQLITE_FUNCTION && column == "count" {
				countQueries++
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
	list := application.NewListURLsUseCase(repository.NewSQLiteURLRepository(db), repository.NewSQLiteClickRepository(db))
	req := application.ListURLsRequest{CreatedBy: "owner"}
	for _, limit := range []int{1, 20, 100} {
		req.Limit = limit
		countQueries = 0
		result, err := list.Execute(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if countQueries != 2 {
			t.Errorf("limit %d: got %d count queries, want 2", limit, countQueries)
		}
		if result.Total != 100 || len(result.URLs) != limit || result.URLs[0].ID != 100 || result.URLs[0].ClickCount != 2 {
			t.Fatalf("limit %d: unexpected results %+v", limit, result)
		}
	}
	req.Offset = 99
	page, err := list.Execute(ctx, req)
	if err != nil || len(page.URLs) != 1 || page.URLs[0].ID != 1 || page.URLs[0].ClickCount != 0 {
		t.Fatalf("last page: %+v, %v", page, err)
	}
	if _, dropErr := db.ExecContext(ctx, "DROP TABLE clicks"); dropErr != nil {
		t.Fatal(dropErr)
	}
	result, err := list.Execute(ctx, req)
	if err == nil || result != nil {
		t.Fatalf("expected count failure, got %+v, %v", result, err)
	}
}
