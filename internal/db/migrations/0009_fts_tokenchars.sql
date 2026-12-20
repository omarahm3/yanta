-- +goose Up
-- '.' and '/' as tokenchars glued sentence punctuation and path separators onto words
DROP TABLE IF EXISTS fts_doc;

CREATE VIRTUAL TABLE fts_doc USING fts5 (
    title,
    headings,
    body,
    code,
    path UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2 tokenchars ''-_@#'''
);

DROP TABLE IF EXISTS fts_journal;

CREATE VIRTUAL TABLE fts_journal USING fts5 (
    content,
    tags,
    project_alias UNINDEXED,
    date UNINDEXED,
    entry_id UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2 tokenchars ''-_@#'''
);

-- Invalidate the scan skip key so the next startup scan re-indexes every file into fts_doc
UPDATE doc SET mtime_ns = 0;

-- +goose Down
DROP TABLE IF EXISTS fts_doc;

CREATE VIRTUAL TABLE fts_doc USING fts5 (
    title,
    headings,
    body,
    code,
    path UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2 tokenchars ''.-_/@#'''
);

DROP TABLE IF EXISTS fts_journal;

CREATE VIRTUAL TABLE fts_journal USING fts5 (
    content,
    tags,
    project_alias UNINDEXED,
    date UNINDEXED,
    entry_id UNINDEXED,
    tokenize = 'unicode61 remove_diacritics 2 tokenchars ''.-_/@#'''
);

UPDATE doc SET mtime_ns = 0;
