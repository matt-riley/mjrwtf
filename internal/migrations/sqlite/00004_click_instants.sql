-- +goose Up
-- Apply offsets to whole seconds before appending fractional digits. SQLite
-- date functions round fractions to milliseconds, but Go stores nanoseconds.
ALTER TABLE clicks ADD COLUMN clicked_at_utc TEXT GENERATED ALWAYS AS (
    strftime('%Y-%m-%d %H:%M:%S', substr(clicked_at, 1, 19) ||
        CASE WHEN substr(clicked_at, -6, 1) IN ('+', '-') THEN substr(clicked_at, -6) ELSE '' END)
    || CASE WHEN substr(clicked_at, 20, 1) = '.' THEN
        rtrim(rtrim(substr(clicked_at, 20, length(clicked_at) - 19 -
            CASE WHEN substr(clicked_at, -6, 1) IN ('+', '-') THEN 6
                 WHEN substr(clicked_at, -1) = 'Z' THEN 1 ELSE 0 END), '0'), '.') ELSE '' END
) VIRTUAL;

CREATE INDEX idx_clicks_url_id_clicked_at_utc ON clicks(url_id, clicked_at_utc);

-- +goose Down
DROP INDEX idx_clicks_url_id_clicked_at_utc;
ALTER TABLE clicks DROP COLUMN clicked_at_utc;
