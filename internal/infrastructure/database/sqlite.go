package database

import (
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
