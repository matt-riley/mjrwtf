package repository

import (
	"context"
	"database/sql"
	"time"

	sqliterepo "github.com/matt-riley/mjrwtf/internal/adapters/repository/sqlc/sqlite"
	"github.com/matt-riley/mjrwtf/internal/domain/click"
)

// SQLiteClickRepository implements the Click repository for SQLite
type SQLiteClickRepository struct {
	clickRepositoryBase
	queries *sqliterepo.Queries
	writer  *sqliterepo.Queries
}

// NewSQLiteClickRepository creates a new SQLite Click repository
func NewSQLiteClickRepository(db *sql.DB) *SQLiteClickRepository {
	return NewSQLiteClickRepositoryWithReader(db, db)
}

// NewSQLiteClickRepositoryWithReader keeps writes serialized while allowing concurrent snapshots.
func NewSQLiteClickRepositoryWithReader(writer, reader *sql.DB) *SQLiteClickRepository {
	return &SQLiteClickRepository{
		clickRepositoryBase: clickRepositoryBase{db: reader},
		queries:             sqliterepo.New(reader),
		writer:              sqliterepo.New(writer),
	}
}

// Record records a new click event
func (r *SQLiteClickRepository) Record(ctx context.Context, c *click.Click) error {
	result, err := r.writer.RecordClick(ctx, sqliterepo.RecordClickParams{
		UrlID:          c.URLID,
		ClickedAt:      c.ClickedAt.UTC(),
		Referrer:       stringToStringPtr(c.Referrer),
		ReferrerDomain: stringToStringPtr(c.ReferrerDomain),
		Country:        stringToStringPtr(c.Country),
		UserAgent:      stringToStringPtr(c.UserAgent),
	})

	if err != nil {
		return mapClickSQLError(err)
	}

	c.ID = result.ID
	return nil
}

// GetStatsByURL retrieves aggregate statistics for a specific URL
func (r *SQLiteClickRepository) GetStatsByURL(ctx context.Context, urlID int64) (*click.Stats, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, mapClickSQLError(err)
	}
	// End the read snapshot on all paths, including cancellation.
	defer func() { _ = tx.Rollback() }()
	queries := r.queries.WithTx(tx)

	// Get total count
	totalCount, err := queries.GetTotalClickCount(ctx, urlID)
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	// Get clicks by country
	countryRows, err := queries.GetClicksByCountry(ctx, urlID)
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	byCountry := make(map[string]int64)
	for _, row := range countryRows {
		if row.Country != nil {
			byCountry[*row.Country] = row.Count
		}
	}

	// Get clicks by referrer
	referrerRows, err := queries.GetClicksByReferrer(ctx, urlID)
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	byReferrer := make(map[string]int64)
	for _, row := range referrerRows {
		if row.Referrer != nil {
			byReferrer[*row.Referrer] = row.Count
		}
	}

	// Get clicks by date
	dateRows, err := queries.GetClicksByDate(ctx, urlID)
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	byDate := make(map[string]int64)
	for _, row := range dateRows {
		if row.Date != "" {
			byDate[row.Date] = row.Count
		}
	}

	return &click.Stats{
		URLID:      urlID,
		TotalCount: totalCount,
		ByCountry:  byCountry,
		ByReferrer: byReferrer,
		ByDate:     byDate,
	}, nil
}

// GetStatsByURLAndTimeRange retrieves statistics for a URL within a time range
func (r *SQLiteClickRepository) GetStatsByURLAndTimeRange(ctx context.Context, urlID int64, startTime, endTime time.Time) (*click.TimeRangeStats, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, mapClickSQLError(err)
	}
	// End the read snapshot on all paths, including cancellation.
	defer func() { _ = tx.Rollback() }()
	queries := r.queries.WithTx(tx)

	start, end := utcTimestamp(startTime), utcTimestamp(endTime)
	totalCount, err := queries.GetTotalClickCountInTimeRange(ctx, sqliterepo.GetTotalClickCountInTimeRangeParams{
		UrlID:     urlID,
		StartTime: &start,
		EndTime:   &end,
	})
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	// Get clicks by country in time range
	countryRows, err := queries.GetClicksByCountryInTimeRange(ctx, sqliterepo.GetClicksByCountryInTimeRangeParams{
		UrlID:     urlID,
		StartTime: &start,
		EndTime:   &end,
	})
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	byCountry := make(map[string]int64)
	for _, row := range countryRows {
		if row.Country != nil {
			byCountry[*row.Country] = row.Count
		}
	}

	// Get clicks by referrer in time range
	referrerRows, err := queries.GetClicksByReferrerInTimeRange(ctx, sqliterepo.GetClicksByReferrerInTimeRangeParams{
		UrlID:     urlID,
		StartTime: &start,
		EndTime:   &end,
	})
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	byReferrer := make(map[string]int64)
	for _, row := range referrerRows {
		if row.Referrer != nil {
			byReferrer[*row.Referrer] = row.Count
		}
	}

	return &click.TimeRangeStats{
		URLID:      urlID,
		StartTime:  startTime,
		EndTime:    endTime,
		TotalCount: totalCount,
		ByCountry:  byCountry,
		ByReferrer: byReferrer,
	}, nil
}

// GetTotalClickCount returns the total number of clicks for a URL
func (r *SQLiteClickRepository) GetTotalClickCount(ctx context.Context, urlID int64) (int64, error) {
	count, err := r.queries.GetTotalClickCount(ctx, urlID)
	if err != nil {
		return 0, mapClickSQLError(err)
	}

	return count, nil
}

// GetTotalClickCounts fetches all nonzero counts for a page in one query.
func (r *SQLiteClickRepository) GetTotalClickCounts(ctx context.Context, urlIDs []int64) (map[int64]int64, error) {
	rows, err := r.queries.GetTotalClickCounts(ctx, urlIDs)
	if err != nil {
		return nil, mapClickSQLError(err)
	}
	counts := make(map[int64]int64, len(rows))
	for _, row := range rows {
		counts[row.UrlID] = row.Count
	}
	return counts, nil
}

// GetClicksByCountry returns click counts grouped by country for a URL
func (r *SQLiteClickRepository) GetClicksByCountry(ctx context.Context, urlID int64) (map[string]int64, error) {
	rows, err := r.queries.GetClicksByCountry(ctx, urlID)
	if err != nil {
		return nil, mapClickSQLError(err)
	}

	result := make(map[string]int64)
	for _, row := range rows {
		if row.Country != nil {
			result[*row.Country] = row.Count
		}
	}

	return result, nil
}
