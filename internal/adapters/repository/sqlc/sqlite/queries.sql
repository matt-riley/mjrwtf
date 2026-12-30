-- ============================================================================
-- URL Queries
-- ============================================================================

-- name: CreateURL :one
INSERT INTO urls (short_code, original_url, created_at, created_by)
VALUES (?, ?, ?, ?)
RETURNING id, short_code, original_url, created_at, created_by;

-- name: FindURLByShortCode :one
SELECT *
FROM urls
WHERE short_code = ? AND deleted = 0;

-- name: MarkURLDeleted :execrows
-- Reserve a code outside the public alphabet to free the original immediately.
UPDATE urls SET deleted = 1, short_code = '/' || id
WHERE id = ? AND deleted = 0;

-- name: NextPendingDeletion :one
SELECT id FROM urls WHERE deleted = 1 ORDER BY id LIMIT 1;

-- name: DeleteClickBatch :execrows
DELETE FROM clicks WHERE id IN (
    SELECT c.id FROM clicks c WHERE c.url_id = ? ORDER BY c.clicked_at_utc LIMIT ?
);

-- name: FinishURLDeletion :exec
DELETE FROM urls WHERE id = ? AND deleted = 1
  AND NOT EXISTS (SELECT 1 FROM clicks WHERE clicks.url_id = urls.id);

-- name: ListURLs :many
SELECT *
FROM urls
WHERE deleted = 0 AND created_by = ?
ORDER BY created_at_utc DESC, id DESC
LIMIT ? OFFSET ?;

-- name: ListAllURLs :many
SELECT *
FROM urls
WHERE deleted = 0
ORDER BY created_at_utc DESC, id DESC
LIMIT ? OFFSET ?;

-- name: ListURLsByCreatedByAndTimeRange :many
SELECT *
FROM urls
WHERE deleted = 0 AND created_by = ?
  AND created_at_utc >= sqlc.arg(start_time)
  AND created_at_utc <= sqlc.arg(end_time)
ORDER BY created_at_utc DESC, id DESC;

-- name: CountURLs :one
SELECT COUNT(*) as count
FROM urls WHERE deleted = 0;

-- name: CountURLsByCreatedBy :one
SELECT COUNT(*) as count
FROM urls
WHERE deleted = 0 AND created_by = ?;

-- ============================================================================
-- URL Status Queries
-- ============================================================================

-- name: GetURLStatusByURLID :one
SELECT url_id, last_checked_at, last_status_code, gone_at, archive_url, archive_checked_at
FROM url_status
WHERE url_id = ?;

-- name: UpsertURLStatus :exec
INSERT INTO url_status (
    url_id,
    last_checked_at,
    last_status_code,
    gone_at,
    archive_url,
    archive_checked_at
) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(url_id) DO UPDATE SET
    last_checked_at = excluded.last_checked_at,
    last_status_code = excluded.last_status_code,
    gone_at = excluded.gone_at,
    archive_url = excluded.archive_url,
    archive_checked_at = excluded.archive_checked_at;

-- name: ListURLsDueForStatusCheck :many
SELECT
    u.id AS url_id,
    u.short_code,
    u.original_url,
    us.last_checked_at,
    us.last_status_code,
    us.gone_at,
    us.archive_url,
    us.archive_checked_at
FROM urls u
LEFT JOIN url_status us ON us.url_id = u.id
WHERE u.deleted = 0 AND (us.last_checked_at IS NULL
   OR (us.gone_at IS NULL AND us.last_checked_at <= ?)
   OR (us.gone_at IS NOT NULL AND us.last_checked_at <= ?))
ORDER BY COALESCE(us.last_checked_at, u.created_at_utc) ASC
LIMIT ?;

-- ============================================================================
-- Click Queries
-- ============================================================================

-- name: RecordClick :one
INSERT INTO clicks (url_id, clicked_at, referrer, referrer_domain, country, user_agent)
SELECT sqlc.arg(url_id), sqlc.arg(clicked_at), sqlc.narg(referrer), sqlc.narg(referrer_domain), sqlc.narg(country), sqlc.narg(user_agent)
WHERE EXISTS (SELECT 1 FROM urls WHERE id = sqlc.arg(url_id) AND deleted = 0)
RETURNING id, url_id, clicked_at, referrer, referrer_domain, country, user_agent;

-- name: GetTotalClickCounts :many
SELECT url_id, COUNT(*) AS count
FROM clicks
WHERE url_id IN (sqlc.slice('url_ids'))
GROUP BY url_id;

-- name: GetTotalClickCount :one
SELECT COUNT(*) as count
FROM clicks
WHERE url_id = ?;

-- name: GetClicksByCountry :many
SELECT country, COUNT(*) as count
FROM clicks
WHERE url_id = ?
  AND country IS NOT NULL
  AND country != ''
GROUP BY country
ORDER BY count DESC;

-- name: GetClicksByReferrer :many
SELECT referrer, COUNT(*) as count
FROM clicks
WHERE url_id = ?
  AND referrer IS NOT NULL
  AND referrer != ''
GROUP BY referrer
ORDER BY count DESC
LIMIT 10;

-- name: GetClicksByDate :many
SELECT CAST(substr(clicked_at_utc, 1, 10) AS TEXT) as date, COUNT(*) as count
FROM clicks
WHERE url_id = ?
GROUP BY substr(clicked_at_utc, 1, 10)
ORDER BY substr(clicked_at_utc, 1, 10) DESC;

-- name: GetTotalClickCountInTimeRange :one
SELECT COUNT(*) as count
FROM clicks
WHERE url_id = ?
  AND clicked_at_utc >= sqlc.arg(start_time)
  AND clicked_at_utc <= sqlc.arg(end_time);

-- name: GetClicksByCountryInTimeRange :many
SELECT country, COUNT(*) as count
FROM clicks
WHERE url_id = ?
  AND clicked_at_utc >= sqlc.arg(start_time)
  AND clicked_at_utc <= sqlc.arg(end_time)
  AND country IS NOT NULL
  AND country != ''
GROUP BY country
ORDER BY count DESC;

-- name: GetClicksByReferrerInTimeRange :many
SELECT referrer, COUNT(*) as count
FROM clicks
WHERE url_id = ?
  AND clicked_at_utc >= sqlc.arg(start_time)
  AND clicked_at_utc <= sqlc.arg(end_time)
  AND referrer IS NOT NULL
  AND referrer != ''
GROUP BY referrer
ORDER BY count DESC
LIMIT 10;
