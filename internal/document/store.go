package document

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"yanta/internal/project"
)

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type queryExecer interface {
	queryer
	execer
}

type Store struct {
	db *sql.DB
}

type GetFilters struct {
	ProjectAlias   *string
	TitleLike      *string
	HasCode        *bool
	HasImages      *bool
	HasLinks       *bool
	IncludeDeleted bool
	// OrderByUpdated orders by updated_at DESC (most recently modified first)
	// instead of the default created_at DESC.
	OrderByUpdated bool
	// Limit caps the number of rows returned; 0 means no limit.
	Limit int
	// Offset skips that many rows before returning; 0 means none.
	Offset int
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Create(ctx context.Context, d *Document) (*Document, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	d, err = s.create(ctx, tx, d)
	if err != nil {
		return nil, fmt.Errorf("creating document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	return d, nil
}

func (s *Store) CreateTx(ctx context.Context, tx *sql.Tx, d *Document) (*Document, error) {
	return s.create(ctx, tx, d)
}

func (s *Store) GetByPath(ctx context.Context, path string) (*Document, error) {
	return s.getByPath(ctx, s.db, path)
}

func (s *Store) GetByPathTx(ctx context.Context, tx *sql.Tx, path string) (*Document, error) {
	return s.getByPath(ctx, tx, path)
}

func (s *Store) GetByPathIncludingDeleted(ctx context.Context, path string) (*Document, error) {
	return s.getByPathIncludingDeleted(ctx, s.db, path)
}

func (s *Store) GetByPathIncludingDeletedTx(ctx context.Context, tx *sql.Tx, path string) (*Document, error) {
	return s.getByPathIncludingDeleted(ctx, tx, path)
}

func (s *Store) Get(ctx context.Context, filters *GetFilters) ([]*Document, error) {
	return s.get(ctx, s.db, filters)
}

func (s *Store) GetTx(ctx context.Context, tx *sql.Tx, filters *GetFilters) ([]*Document, error) {
	return s.get(ctx, tx, filters)
}

func (s *Store) Update(ctx context.Context, d *Document) (*Document, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	d, err = s.update(ctx, tx, d)
	if err != nil {
		return nil, fmt.Errorf("updating document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	return d, nil
}

func (s *Store) UpdateTx(ctx context.Context, tx *sql.Tx, d *Document) (*Document, error) {
	return s.update(ctx, tx, d)
}

func (s *Store) SoftDelete(ctx context.Context, path string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if err := s.softDelete(ctx, tx, path); err != nil {
		return fmt.Errorf("soft deleting document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (s *Store) SoftDeleteTx(ctx context.Context, tx *sql.Tx, path string) error {
	return s.softDelete(ctx, tx, path)
}

func (s *Store) Restore(ctx context.Context, path string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if err := s.restore(ctx, tx, path); err != nil {
		return fmt.Errorf("restoring document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (s *Store) RestoreTx(ctx context.Context, tx *sql.Tx, path string) error {
	return s.restore(ctx, tx, path)
}

func (s *Store) HardDelete(ctx context.Context, path string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if err := s.hardDelete(ctx, tx, path); err != nil {
		return fmt.Errorf("hard deleting document: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (s *Store) HardDeleteTx(ctx context.Context, tx *sql.Tx, path string) error {
	return s.hardDelete(ctx, tx, path)
}

func (s *Store) SoftDeleteByProject(ctx context.Context, projectAlias string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if err := s.softDeleteByProject(ctx, tx, projectAlias); err != nil {
		return fmt.Errorf("soft deleting documents by project: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

func (s *Store) SoftDeleteByProjectTx(ctx context.Context, tx *sql.Tx, projectAlias string) error {
	return s.softDeleteByProject(ctx, tx, projectAlias)
}

// ListPathsArchivedWithProject returns the documents a project delete archived:
// those whose deleted_at equals the project's own deleted_at.
func (s *Store) ListPathsArchivedWithProject(ctx context.Context, projectAlias string) ([]string, error) {
	return s.listPathsArchivedWithProject(ctx, s.db, projectAlias)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func intToBool(i int) bool {
	return i == 1
}

func (s *Store) create(ctx context.Context, qe queryExecer, d *Document) (*Document, error) {
	if d == nil {
		return nil, fmt.Errorf("document is required")
	}

	if err := Validate(d); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	kind := d.Kind
	if kind == "" {
		kind = DocumentKindDocument
	}

	query := `
		INSERT INTO doc (path, project_alias, title, kind, mtime_ns, size_bytes, has_code, has_images, has_links, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`

	_, err := qe.ExecContext(ctx, query, d.Path, d.ProjectAlias, d.Title, kind, d.ModificationTime, d.Size, boolToInt(d.HasCode), boolToInt(d.HasImages), boolToInt(d.HasLinks), d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create document: %w", err)
	}

	return d, nil
}

func (s *Store) getByPath(ctx context.Context, q queryer, path string) (*Document, error) {
	d := new(Document)

	query := `
		SELECT path, project_alias, COALESCE(title, ''), kind, mtime_ns, size_bytes, has_code, has_images, has_links, created_at, updated_at, COALESCE(deleted_at, '')
		FROM doc
		WHERE path = ? AND deleted_at IS NULL;
	`

	var hasCodeInt, hasImagesInt, hasLinksInt int
	err := q.QueryRowContext(ctx, query, path).Scan(
		&d.Path,
		&d.ProjectAlias,
		&d.Title,
		&d.Kind,
		&d.ModificationTime,
		&d.Size,
		&hasCodeInt,
		&hasImagesInt,
		&hasLinksInt,
		&d.CreatedAt,
		&d.UpdatedAt,
		&d.DeletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get document: %w", err)
	}

	d.HasCode = intToBool(hasCodeInt)
	d.HasImages = intToBool(hasImagesInt)
	d.HasLinks = intToBool(hasLinksInt)

	return d, nil
}

func (s *Store) getByPathIncludingDeleted(ctx context.Context, q queryer, path string) (*Document, error) {
	d := new(Document)

	query := `
		SELECT path, project_alias, COALESCE(title, ''), kind, mtime_ns, size_bytes, has_code, has_images, has_links, created_at, updated_at, COALESCE(deleted_at, '')
		FROM doc
		WHERE path = ?;
	`

	var hasCodeInt, hasImagesInt, hasLinksInt int
	err := q.QueryRowContext(ctx, query, path).Scan(
		&d.Path,
		&d.ProjectAlias,
		&d.Title,
		&d.Kind,
		&d.ModificationTime,
		&d.Size,
		&hasCodeInt,
		&hasImagesInt,
		&hasLinksInt,
		&d.CreatedAt,
		&d.UpdatedAt,
		&d.DeletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get document: %w", err)
	}

	d.HasCode = intToBool(hasCodeInt)
	d.HasImages = intToBool(hasImagesInt)
	d.HasLinks = intToBool(hasLinksInt)

	return d, nil
}

func (s *Store) get(ctx context.Context, q queryer, filters *GetFilters) ([]*Document, error) {
	conditions := []string{}
	args := []any{}

	if !filters.IncludeDeleted {
		conditions = append(conditions, "deleted_at IS NULL")
	}

	if filters.ProjectAlias != nil {
		conditions = append(conditions, "project_alias = ?")
		args = append(args, *filters.ProjectAlias)
	}

	if filters.TitleLike != nil {
		conditions = append(conditions, "title LIKE ?")
		args = append(args, "%"+*filters.TitleLike+"%")
	}

	// Bind via boolToInt to match how these columns are written (0/1); binding a
	// raw Go bool only works by driver coincidence.
	if filters.HasCode != nil {
		conditions = append(conditions, "has_code = ?")
		args = append(args, boolToInt(*filters.HasCode))
	}

	if filters.HasImages != nil {
		conditions = append(conditions, "has_images = ?")
		args = append(args, boolToInt(*filters.HasImages))
	}

	if filters.HasLinks != nil {
		conditions = append(conditions, "has_links = ?")
		args = append(args, boolToInt(*filters.HasLinks))
	}

	query := `
		SELECT path, project_alias, COALESCE(title, ''), kind, mtime_ns, size_bytes, has_code, has_images, has_links, created_at, updated_at, COALESCE(deleted_at, ''),
		       COALESCE((SELECT GROUP_CONCAT(dt.tag, ' ') FROM doc_tag dt WHERE dt.path = doc.path), '')
		FROM doc
	`

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	if filters.OrderByUpdated {
		query += " ORDER BY updated_at DESC"
	} else {
		query += " ORDER BY created_at DESC"
	}

	switch {
	case filters.Limit > 0:
		query += " LIMIT ?"
		args = append(args, filters.Limit)
	case filters.Offset > 0:
		query += " LIMIT -1"
	}
	if filters.Offset > 0 {
		query += " OFFSET ?"
		args = append(args, filters.Offset)
	}

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query documents: %w", err)
	}
	defer rows.Close()

	documents := make([]*Document, 0)
	for rows.Next() {
		d := new(Document)
		var hasCodeInt, hasImagesInt, hasLinksInt int
		var tags string
		err := rows.Scan(
			&d.Path,
			&d.ProjectAlias,
			&d.Title,
			&d.Kind,
			&d.ModificationTime,
			&d.Size,
			&hasCodeInt,
			&hasImagesInt,
			&hasLinksInt,
			&d.CreatedAt,
			&d.UpdatedAt,
			&d.DeletedAt,
			&tags,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan document row: %w", err)
		}

		d.HasCode = intToBool(hasCodeInt)
		d.HasImages = intToBool(hasImagesInt)
		d.HasLinks = intToBool(hasLinksInt)
		// Tags match [a-z0-9_-], so a space is a safe GROUP_CONCAT separator.
		d.Tags = strings.Fields(tags)
		slices.Sort(d.Tags)

		documents = append(documents, d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating document rows: %w", err)
	}

	return documents, nil
}

func (s *Store) update(ctx context.Context, qe queryExecer, d *Document) (*Document, error) {
	if d == nil {
		return nil, fmt.Errorf("document is required")
	}

	if err := Validate(d); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	kind := d.Kind
	if kind == "" {
		kind = DocumentKindDocument
	}

	query := `
		UPDATE doc
		SET project_alias = ?, title = ?, kind = ?, mtime_ns = ?, size_bytes = ?, has_code = ?, has_images = ?, has_links = ?, created_at = ?, updated_at = ?
		WHERE path = ?
		RETURNING path, project_alias, title, kind, mtime_ns, size_bytes, has_code, has_images, has_links, created_at, updated_at, COALESCE(deleted_at, '');
	`

	updatedDocument := &Document{}
	var hasCodeInt, hasImagesInt, hasLinksInt int
	err := qe.QueryRowContext(ctx, query, d.ProjectAlias, d.Title, kind, d.ModificationTime, d.Size, boolToInt(d.HasCode), boolToInt(d.HasImages), boolToInt(d.HasLinks), d.CreatedAt, d.UpdatedAt, d.Path).Scan(
		&updatedDocument.Path,
		&updatedDocument.ProjectAlias,
		&updatedDocument.Title,
		&updatedDocument.Kind,
		&updatedDocument.ModificationTime,
		&updatedDocument.Size,
		&hasCodeInt,
		&hasImagesInt,
		&hasLinksInt,
		&updatedDocument.CreatedAt,
		&updatedDocument.UpdatedAt,
		&updatedDocument.DeletedAt,
	)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("no document found with path %s", d.Path)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to update document: %w", err)
	}

	updatedDocument.HasCode = intToBool(hasCodeInt)
	updatedDocument.HasImages = intToBool(hasImagesInt)
	updatedDocument.HasLinks = intToBool(hasLinksInt)

	return updatedDocument, nil
}

func (s *Store) softDelete(ctx context.Context, qe queryExecer, path string) error {
	query := `
		UPDATE doc
		SET deleted_at = strftime('%Y-%m-%d %H:%M:%f', 'now')
		WHERE path = ? AND deleted_at IS NULL;
	`

	result, err := qe.ExecContext(ctx, query, path)
	if err != nil {
		return fmt.Errorf("failed to soft delete document: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("document not found or already deleted: %s", path)
	}

	return nil
}

func (s *Store) restore(ctx context.Context, qe queryExecer, path string) error {
	query := `
		UPDATE doc
		SET deleted_at = NULL
		WHERE path = ? AND deleted_at IS NOT NULL;
	`

	result, err := qe.ExecContext(ctx, query, path)
	if err != nil {
		return fmt.Errorf("failed to restore document: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("document not found or not deleted: %s", path)
	}

	return nil
}

func (s *Store) hardDelete(ctx context.Context, qe queryExecer, path string) error {
	query := `
		DELETE FROM doc
		WHERE path = ?;
	`

	result, err := qe.ExecContext(ctx, query, path)
	if err != nil {
		return fmt.Errorf("failed to hard delete document: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("document not found: %s", path)
	}

	return nil
}

func (s *Store) softDeleteByProject(ctx context.Context, qe queryExecer, projectAlias string) error {
	if err := project.ValidateAlias(projectAlias); err != nil {
		return fmt.Errorf("invalid project alias: %w", err)
	}

	var projectDeletedAt sql.NullString
	err := qe.QueryRowContext(ctx, `SELECT deleted_at FROM project WHERE alias = ?`, projectAlias).Scan(&projectDeletedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("reading project deleted_at: %w", err)
	}
	if !projectDeletedAt.Valid {
		return fmt.Errorf("project %s is not archived", projectAlias)
	}

	query := `
		UPDATE doc
		SET deleted_at = ?
		WHERE project_alias = ? AND deleted_at IS NULL;
	`

	if _, err := qe.ExecContext(ctx, query, projectDeletedAt.String, projectAlias); err != nil {
		return fmt.Errorf("failed to soft delete documents by project: %w", err)
	}

	return nil
}

func (s *Store) listPathsArchivedWithProject(ctx context.Context, q queryer, projectAlias string) ([]string, error) {
	query := `
		SELECT doc.path
		FROM doc
		JOIN project ON project.alias = doc.project_alias
		WHERE doc.project_alias = ? AND doc.deleted_at = project.deleted_at
		ORDER BY doc.path;
	`

	rows, err := q.QueryContext(ctx, query, projectAlias)
	if err != nil {
		return nil, fmt.Errorf("listing documents archived with project: %w", err)
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("scanning document path: %w", err)
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating document paths: %w", err)
	}

	return paths, nil
}
