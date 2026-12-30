-- +goose Up
-- Apply offsets to whole seconds before appending fractional digits. SQLite
-- date functions round fractions to milliseconds, but Go stores nanoseconds.
ALTER TABLE urls ADD COLUMN created_at_utc TEXT GENERATED ALWAYS AS (
    strftime('%Y-%m-%d %H:%M:%S', substr(created_at, 1, 19) ||
        CASE WHEN substr(created_at, -6, 1) IN ('+', '-') THEN substr(created_at, -6) ELSE '' END)
    || CASE WHEN substr(created_at, 20, 1) = '.' THEN
        rtrim(rtrim(substr(created_at, 20, length(created_at) - 19 -
            CASE WHEN substr(created_at, -6, 1) IN ('+', '-') THEN 6
                 WHEN substr(created_at, -1) = 'Z' THEN 1 ELSE 0 END), '0'), '.') ELSE '' END
) VIRTUAL;

-- The URL stays as the foreign-key parent until all click batches finish.
ALTER TABLE urls ADD COLUMN deleted INTEGER NOT NULL DEFAULT 0;
CREATE INDEX idx_urls_pending_deletion ON urls(id) WHERE deleted = 1;

CREATE INDEX idx_urls_created_at_utc ON urls(created_at_utc);
CREATE INDEX idx_urls_created_by_created_at_utc ON urls(created_by, created_at_utc);
DROP INDEX idx_urls_created_at;
DROP INDEX idx_urls_created_by;

-- Keep the UTC range index from 00004. Use partial covering indexes for
-- breakdowns so all-time analytics can group in index order.
DROP INDEX idx_clicks_clicked_at;
DROP INDEX idx_clicks_referrer_domain;
DROP INDEX idx_clicks_url_id_clicked_at;
CREATE INDEX idx_clicks_url_id_country ON clicks(url_id, country, clicked_at_utc)
    WHERE country IS NOT NULL AND country != '';
CREATE INDEX idx_clicks_url_id_referrer ON clicks(url_id, referrer, clicked_at_utc)
    WHERE referrer IS NOT NULL AND referrer != '';
CREATE INDEX idx_clicks_url_id_day ON clicks(url_id, substr(clicked_at_utc, 1, 10));

-- +goose Down
-- Complete pending deletions before dropping the marker so rollback cannot
-- make a deleted link visible again.
DELETE FROM urls WHERE deleted = 1;
DROP INDEX idx_urls_pending_deletion;
ALTER TABLE urls DROP COLUMN deleted;
DROP INDEX idx_clicks_url_id_day;
DROP INDEX idx_clicks_url_id_referrer;
DROP INDEX idx_clicks_url_id_country;
CREATE INDEX idx_clicks_url_id_clicked_at ON clicks(url_id, clicked_at);
CREATE INDEX idx_clicks_clicked_at ON clicks(clicked_at);
CREATE INDEX idx_clicks_referrer_domain ON clicks(referrer_domain);
CREATE INDEX idx_urls_created_at ON urls(created_at);
CREATE INDEX idx_urls_created_by ON urls(created_by);
DROP INDEX idx_urls_created_by_created_at_utc;
DROP INDEX idx_urls_created_at_utc;
ALTER TABLE urls DROP COLUMN created_at_utc;
