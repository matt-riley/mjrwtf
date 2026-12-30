package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/matt-riley/mjrwtf/internal/migrations"
	"github.com/pressly/goose/v3"
)

// CheckSchema is read-only. In particular, probing an empty file must not
// initialise Goose's version table or run migrations on the operator's behalf.
func CheckSchema(ctx context.Context, db *sql.DB) error {
	files, err := migrations.SQLiteMigrations.ReadDir(migrations.SQLiteDir)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, "SELECT version_id FROM goose_db_version WHERE is_applied = 1")
	if err != nil {
		return fmt.Errorf("cannot read migration history: %w", err)
	}
	defer rows.Close()
	applied := make(map[int64]bool)
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			return err
		}
		applied[version] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, file := range files {
		version, err := goose.NumericComponent(file.Name())
		if err != nil {
			return err
		}
		if !applied[version] {
			return fmt.Errorf("missing migration %s", file.Name())
		}
	}
	return nil
}
