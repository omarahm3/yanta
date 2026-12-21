-- +goose Up
-- doc timestamps now come from each file's meta as fixed-width UTC ISO strings.
UPDATE doc SET created_at = replace(created_at, ' ', 'T') || 'Z' WHERE created_at NOT LIKE '%Z';
UPDATE doc SET updated_at = replace(updated_at, ' ', 'T') || 'Z' WHERE updated_at NOT LIKE '%Z';

-- Stored updated_at values are scan times, not edit times. Clearing the scan
-- skip key makes the next startup scan re-read every file's meta timestamps.
UPDATE doc SET mtime_ns = 0;

-- +goose Down
SELECT 1;
