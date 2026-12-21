-- +goose Up
-- fts_doc.path is UNINDEXED, so deleting by path scans the whole FTS table; map path to rowid instead
DELETE FROM fts_doc WHERE rowid NOT IN (SELECT MAX(rowid) FROM fts_doc GROUP BY path);

CREATE TABLE IF NOT EXISTS fts_doc_rowid (
    path TEXT PRIMARY KEY,
    rid INTEGER NOT NULL
);

INSERT INTO fts_doc_rowid (path, rid) SELECT path, rowid FROM fts_doc;

-- +goose Down
DROP TABLE IF EXISTS fts_doc_rowid;
