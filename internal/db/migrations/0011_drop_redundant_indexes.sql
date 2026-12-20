-- +goose Up
-- Unread indexes, and indexes duplicating a PRIMARY KEY or UNIQUE prefix
DROP INDEX IF EXISTS idx_doc_has_code;

DROP INDEX IF EXISTS idx_doc_has_images;

DROP INDEX IF EXISTS idx_doc_has_links;

DROP INDEX IF EXISTS idx_doc_mtime;

DROP INDEX IF EXISTS idx_doc_tag_path;

DROP INDEX IF EXISTS idx_doc_link_path;

DROP INDEX IF EXISTS idx_doc_asset_path;

DROP INDEX IF EXISTS idx_project_alias;

DROP INDEX IF EXISTS idx_tag_active;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_project_alias ON project (alias)
WHERE
    deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_doc_mtime ON doc (mtime_ns DESC)
WHERE
    deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_doc_has_code ON doc (has_code)
WHERE
    has_code = 1
    AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_doc_has_images ON doc (has_images)
WHERE
    has_images = 1
    AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_doc_has_links ON doc (has_links)
WHERE
    has_links = 1
    AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_tag_active ON tag (name)
WHERE
    deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_doc_tag_path ON doc_tag (path);

CREATE INDEX IF NOT EXISTS idx_doc_link_path ON doc_link (path);

CREATE INDEX IF NOT EXISTS idx_doc_asset_path ON doc_asset (path);
