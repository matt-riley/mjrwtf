package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
)

const (
	// SQLiteMaxOpenConns is the recommended maximum number of open connections for SQLite.
	SQLiteMaxOpenConns = 1

	// SQLiteBusyTimeoutMs is the busy timeout, in milliseconds, applied via the SQLite DSN.
	SQLiteBusyTimeoutMs = 5000
)

// NormalizeSQLiteDSN ensures our default SQLite settings are applied via DSN parameters.
// Foreign keys must be enabled for every connection, including replacements.
func NormalizeSQLiteDSN(dsn string) string {
	path, query, _ := strings.Cut(dsn, "?")
	params, _ := url.ParseQuery(query)
	params.Del("_fk")
	params.Set("_foreign_keys", "on")
	if !params.Has("_journal_mode") && !params.Has("_journal") {
		params.Set("_journal_mode", "WAL")
		if !params.Has("_busy_timeout") && !params.Has("_timeout") {
			params.Set("_busy_timeout", fmt.Sprint(SQLiteBusyTimeoutMs))
		}
	}
	return path + "?" + params.Encode()
}

// OpenAnalyticsReader isolates long read transactions from the single writer.
// In-memory and rollback-journal databases must use the existing connection.
func OpenAnalyticsReader(ctx context.Context, writer *sql.DB) (*sql.DB, error) {
	var seq int
	var name, path, mode string
	if err := writer.QueryRowContext(ctx, "PRAGMA database_list").Scan(&seq, &name, &path); err != nil {
		return nil, err
	}
	if path == "" {
		// Every connection to a private in-memory database has its own schema.
		writer.SetMaxOpenConns(1)
		return nil, nil
	}
	if err := writer.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return nil, err
	}
	if !strings.EqualFold(mode, "wal") {
		return nil, nil
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_query_only=on&_busy_timeout=5000"}
	db, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
