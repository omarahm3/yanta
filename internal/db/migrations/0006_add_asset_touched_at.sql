-- +goose Up
-- Track when an asset was last uploaded or unlinked so orphan GC grace starts there

ALTER TABLE asset ADD COLUMN touched_at TEXT;

UPDATE asset SET touched_at = created_at;

-- Update schema version
UPDATE kv SET value = '4' WHERE key = 'schema_version';

-- +goose Down
ALTER TABLE asset DROP COLUMN touched_at;

-- Revert schema version
UPDATE kv SET value = '3' WHERE key = 'schema_version';
