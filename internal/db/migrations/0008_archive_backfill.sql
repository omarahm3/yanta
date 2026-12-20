-- +goose Up
-- Archive state moves from the DB into the vault files. The next vault scan
-- copies every DB-archived doc and project into its file, then clears this key.
INSERT OR IGNORE INTO kv (key, value) VALUES ('archive_backfill_pending', '1');

-- +goose Down
DELETE FROM kv WHERE key = 'archive_backfill_pending';
