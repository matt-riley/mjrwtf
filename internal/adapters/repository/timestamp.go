package repository

import "time"

// utcTimestamp matches the UTC keys in the SQLite generated columns.
func utcTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05.999999999")
}
