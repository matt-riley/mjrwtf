---
title: Database Schema
description: SQLite database schema reference for mjr.wtf.
---

This document describes the database schema for the mjr.wtf URL shortener application.

Note: The active Goose migrations (and sqlc config) are currently **SQLite-only**.

The schema is defined in migration files located in `internal/migrations/sqlite/`. For information on running migrations, see [Database Migrations](/operations/migrations/).

## Tables

### urls
Stores shortened URLs with their original destinations.

| Column | Type | Description |
|--------|------|-------------|
| `id` | INTEGER | Primary key, auto-incrementing |
| `short_code` | VARCHAR(255) | Unique identifier for the shortened URL (e.g., "abc123") |
| `original_url` | TEXT | The destination URL |
| `created_at` | TIMESTAMP | Creation time, stored in UTC for new links |
| `created_at_utc` | TEXT | Generated UTC sort key preserving fractional seconds |
| `deleted` | INTEGER | 1 while the server removes a deleted link's clicks, 0 for active links |
| `created_by` | VARCHAR(255) | User/system that created this URL (API key, user ID, etc.) |

**Constraints:**
- UNIQUE on `short_code`
- NOT NULL on `short_code`, `original_url`, `created_at`, `created_by`

**Indexes:**
- `short_code` is automatically indexed via its UNIQUE constraint - Critical for redirect performance
- `idx_urls_created_at_utc` on `created_at_utc` for chronological listing
- `idx_urls_created_by_created_at_utc` on `(created_by, created_at_utc)` for owner-specific listing
- `idx_urls_pending_deletion` on `id` for rows awaiting cleanup

### clicks
Stores analytics data for each click on a shortened URL.

| Column | Type | Description |
|--------|------|-------------|
| `id` | INTEGER | Primary key, auto-incrementing |
| `url_id` | INTEGER | Foreign key reference to `urls.id` |
| `clicked_at` | TIMESTAMP | When the click occurred |
| `clicked_at_utc` | TEXT | Generated UTC key for inclusive time ranges and daily grouping |
| `referrer` | TEXT | HTTP Referer header (nullable) |
| `country` | VARCHAR(2) | ISO 3166-1 alpha-2 country code (nullable) |
| `user_agent` | TEXT | User-Agent header (nullable) |
| `referrer_domain` | VARCHAR(255) | Parsed domain from `referrer` for domain analytics (nullable) |

**Constraints:**
- FOREIGN KEY `url_id` REFERENCES `urls(id)` ON DELETE CASCADE
- NOT NULL on `url_id`, `clicked_at`

**Indexes:**
- `idx_clicks_url_id_clicked_at_utc` on `(url_id, clicked_at_utc)` covers inclusive time ranges.
- `idx_clicks_url_id_country` and `idx_clicks_url_id_referrer` cover nonempty values grouped by country and referrer.
- `idx_clicks_url_id_day` on `(url_id, substr(clicked_at_utc, 1, 10))` groups clicks by UTC day.

### url_status
Stores periodic destination status + archive lookup results for each URL.

| Column | Type | Description |
|--------|------|-------------|
| `url_id` | INTEGER | Primary key; foreign key to `urls.id` |
| `last_checked_at` | TIMESTAMP | Last time the destination was checked (nullable) |
| `last_status_code` | INTEGER | Last HTTP status code observed (nullable) |
| `gone_at` | TIMESTAMP | Non-NULL means the destination is confirmed gone (HTTP 404/410) |
| `archive_url` | TEXT | Archived snapshot URL (nullable) |
| `archive_checked_at` | TIMESTAMP | Last time archive lookup ran (nullable) |

**Constraints:**
- FOREIGN KEY `url_id` REFERENCES `urls(id)` ON DELETE CASCADE

**Indexes:**
- `idx_url_status_gone_at` on `gone_at`
- `idx_url_status_last_checked_at` on `last_checked_at`
- `idx_url_status_archive_checked_at` on `archive_checked_at`

## Common Queries

### Redirect Query (most common)
```sql
SELECT original_url FROM urls WHERE short_code = 'abc123' AND deleted = 0;
```

### Record a Click
```sql
INSERT INTO clicks (url_id, referrer, referrer_domain, country, user_agent)
VALUES (1, 'https://google.com/search', 'google.com', 'US', 'Mozilla/5.0...');
```

### Get Click Count
```sql
SELECT COUNT(*) FROM clicks WHERE url_id = 1;
```

### Country Analytics
```sql
SELECT country, COUNT(*) as click_count
FROM clicks
WHERE url_id = 1 AND country IS NOT NULL
GROUP BY country
ORDER BY click_count DESC;
```

### Daily Click Analytics
```sql
SELECT substr(clicked_at_utc, 1, 10) as date, COUNT(*) as clicks
FROM clicks
WHERE url_id = 1
GROUP BY substr(clicked_at_utc, 1, 10)
ORDER BY date DESC;
```

## Performance Considerations

### Indexes
All critical indexes are included in the schema:
- `short_code` lookup is automatically indexed via its UNIQUE constraint for fast redirects (most common operation)
- The UTC index supports queries filtering by URL ID alone or by URL ID and an inclusive time range.
- For file databases in WAL mode, analytics uses a read-only pool of up to two connections. A single connection handles writes.

### SQLite Considerations
- Foreign key constraints must be explicitly enabled: `PRAGMA foreign_keys = ON;`
- Uses `INTEGER PRIMARY KEY AUTOINCREMENT` for auto-increment
- `CURRENT_TIMESTAMP` for default timestamps

## Integration with sqlc

This repo uses [sqlc](https://github.com/sqlc-dev/sqlc); the schema input for sqlc is the SQLite Goose migration files explicitly listed in the repo root `sqlc.yaml`.

Example configuration:
```yaml
version: "2"
sql:
  - name: "sqlite"
    engine: "sqlite"
    schema:
      - "internal/migrations/sqlite/00001_initial_schema.sql"
      - "internal/migrations/sqlite/00002_add_referrer_domain.sql"
      - "internal/migrations/sqlite/00003_add_url_status.sql"
      - "internal/migrations/sqlite/00004_click_instants.sql"
      - "internal/migrations/sqlite/00005_url_lifecycle.sql"
    queries: "internal/adapters/repository/sqlc/sqlite/queries.sql"
    gen:
      go:
        package: "sqliterepo"
        out: "internal/adapters/repository/sqlc/sqlite"
```

Guidance:
- If you add a migration that changes tables used by queries, also add it to the `schema:` list in `sqlc.yaml` (keep migration order).
- Regenerate with `make generate` (or `sqlc generate`).
