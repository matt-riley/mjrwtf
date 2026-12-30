package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqliterepo "github.com/matt-riley/mjrwtf/internal/adapters/repository/sqlc/sqlite"
	"github.com/rs/zerolog"
)

const clickBatchSize = 1000

// RunDeletionCleanup resumes pending jobs on startup and wakes on new deletes.
// Each batch releases the writer before the next database operation.
func (r *SQLiteURLRepository) RunDeletionCleanup(ctx context.Context, timeout time.Duration, logger zerolog.Logger) {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, timeout)
		err := r.cleanBatch(batchCtx)
		cancel()
		switch {
		case err == nil:
			continue
		case errors.Is(err, sql.ErrNoRows):
			select {
			case <-ctx.Done():
				return
			case <-r.pending:
			}
		case ctx.Err() == nil:
			logger.Error().Err(err).Msg("URL cleanup failed, retrying")
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

func (r *SQLiteURLRepository) cleanBatch(ctx context.Context) error {
	id, err := r.queries.NextPendingDeletion(ctx)
	if err != nil {
		return err
	}
	n, err := r.queries.DeleteClickBatch(ctx, sqliterepo.DeleteClickBatchParams{UrlID: id, Limit: clickBatchSize})
	if err != nil || n > 0 {
		return err
	}
	return r.queries.FinishURLDeletion(ctx, id)
}
