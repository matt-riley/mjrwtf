package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqliterepo "github.com/matt-riley/mjrwtf/internal/adapters/repository/sqlc/sqlite"
	"github.com/matt-riley/mjrwtf/internal/domain/url"
)

// SQLiteURLRepository implements the URL repository for SQLite
type SQLiteURLRepository struct {
	urlRepositoryBase
	queries *sqliterepo.Queries
	pending chan struct{}
}

// NewSQLiteURLRepository creates a new SQLite URL repository
func NewSQLiteURLRepository(db *sql.DB) *SQLiteURLRepository {
	return &SQLiteURLRepository{
		urlRepositoryBase: urlRepositoryBase{db: db},
		queries:           sqliterepo.New(db),
		pending:           make(chan struct{}, 1),
	}
}

// Create creates a new shortened URL
func (r *SQLiteURLRepository) Create(ctx context.Context, u *url.URL) error {
	result, err := r.queries.CreateURL(ctx, sqliterepo.CreateURLParams{
		ShortCode:   u.ShortCode,
		OriginalUrl: u.OriginalURL,
		CreatedAt:   u.CreatedAt.UTC(),
		CreatedBy:   u.CreatedBy,
	})

	if err != nil {
		return mapURLSQLError(err)
	}

	u.ID = result.ID
	return nil
}

// FindByShortCode retrieves a URL by its short code
func (r *SQLiteURLRepository) FindByShortCode(ctx context.Context, shortCode string) (*url.URL, error) {
	result, err := r.queries.FindURLByShortCode(ctx, shortCode)
	if err != nil {
		return nil, mapURLSQLError(err)
	}

	return &url.URL{
		ID:          result.ID,
		ShortCode:   result.ShortCode,
		OriginalURL: result.OriginalUrl,
		CreatedAt:   result.CreatedAt,
		CreatedBy:   result.CreatedBy,
	}, nil
}

// Delete removes a URL by its short code.
func (r *SQLiteURLRepository) Delete(ctx context.Context, shortCode string) error {
	link, err := r.FindByShortCode(ctx, shortCode)
	if errors.Is(err, url.ErrURLNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return r.DeleteByID(ctx, link.ID)
}

// DeleteByID makes the URL invisible in one statement. The database marker
// survives shutdown even if the worker has yet to receive this notification.
func (r *SQLiteURLRepository) DeleteByID(ctx context.Context, id int64) error {
	n, err := r.queries.MarkURLDeleted(ctx, id)
	if err != nil {
		return mapURLSQLError(err)
	}
	if n == 0 {
		return url.ErrURLNotFound
	}
	select {
	case r.pending <- struct{}{}:
	default:
	}
	return nil
}

// List retrieves URLs with optional filtering and pagination
func (r *SQLiteURLRepository) List(ctx context.Context, createdBy string, limit, offset int) ([]*url.URL, error) {
	// Handle unlimited case
	if limit == 0 {
		limit = -1 // SQLite uses -1 for no limit
	}

	var (
		results []sqliterepo.Url
		err     error
	)

	if createdBy == "" {
		results, err = r.queries.ListAllURLs(ctx, sqliterepo.ListAllURLsParams{
			Limit:  int64(limit),
			Offset: int64(offset),
		})
	} else {
		results, err = r.queries.ListURLs(ctx, sqliterepo.ListURLsParams{
			CreatedBy: createdBy,
			Limit:     int64(limit),
			Offset:    int64(offset),
		})
	}

	if err != nil {
		return nil, mapURLSQLError(err)
	}

	urls := make([]*url.URL, len(results))
	for i, result := range results {
		urls[i] = &url.URL{
			ID:          result.ID,
			ShortCode:   result.ShortCode,
			OriginalURL: result.OriginalUrl,
			CreatedAt:   result.CreatedAt,
			CreatedBy:   result.CreatedBy,
		}
	}

	return urls, nil
}

// ListByCreatedByAndTimeRange retrieves URLs created by a specific user within a time range
func (r *SQLiteURLRepository) ListByCreatedByAndTimeRange(ctx context.Context, createdBy string, startTime, endTime time.Time) ([]*url.URL, error) {
	start, end := utcTimestamp(startTime), utcTimestamp(endTime)
	results, err := r.queries.ListURLsByCreatedByAndTimeRange(ctx, sqliterepo.ListURLsByCreatedByAndTimeRangeParams{
		CreatedBy: createdBy,
		StartTime: &start,
		EndTime:   &end,
	})

	if err != nil {
		return nil, mapURLSQLError(err)
	}

	urls := make([]*url.URL, len(results))
	for i, result := range results {
		urls[i] = &url.URL{
			ID:          result.ID,
			ShortCode:   result.ShortCode,
			OriginalURL: result.OriginalUrl,
			CreatedAt:   result.CreatedAt,
			CreatedBy:   result.CreatedBy,
		}
	}

	return urls, nil
}

// Count returns the total count of URLs for a specific user
func (r *SQLiteURLRepository) Count(ctx context.Context, createdBy string) (int, error) {
	var (
		count int64
		err   error
	)

	if createdBy == "" {
		count, err = r.queries.CountURLs(ctx)
	} else {
		count, err = r.queries.CountURLsByCreatedBy(ctx, createdBy)
	}

	if err != nil {
		return 0, mapURLSQLError(err)
	}

	return int(count), nil
}
