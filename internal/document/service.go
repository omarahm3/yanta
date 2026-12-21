package document

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"yanta/internal/asset"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/logger"
	"yanta/internal/project"
	"yanta/internal/vault"

	"github.com/google/uuid"
)

type Indexer interface {
	IndexDocument(ctx context.Context, docPath string) error
	IndexDocumentFile(ctx context.Context, docPath string, docFile *DocumentFile) error
	ReindexDocument(ctx context.Context, docPath string) error
	RemoveDocument(ctx context.Context, docPath string) error
}

type ProjectCache interface {
	GetByAlias(ctx context.Context, alias string) (*project.Project, error)
}

type Watcher interface {
	NoteAppWrite(relPath, contentHash string)
}

type Service struct {
	db           *sql.DB
	store        *Store
	fm           *FileManager
	vault        *vault.Vault
	indexer      Indexer
	projectCache ProjectCache
	eventBus     *events.EventBus
	saveMu       sync.Mutex // Serializes Save operations to prevent race conditions
	watcher      Watcher
	gitLock      *git.OperationLock
}

func NewService(db *sql.DB, store *Store, v *vault.Vault, idx Indexer, projectCache ProjectCache, eventBus *events.EventBus, watcher Watcher, gitLock *git.OperationLock) *Service {
	if gitLock == nil {
		panic("document.NewService: gitLock is required")
	}
	return &Service{
		db:           db,
		store:        store,
		fm:           NewFileManager(v),
		vault:        v,
		indexer:      idx,
		projectCache: projectCache,
		eventBus:     eventBus,
		watcher:      watcher,
		gitLock:      gitLock,
	}
}

func (s *Service) emitEvent(eventName string, payload any) {
	if s.eventBus != nil {
		s.eventBus.Emit(eventName, payload)
	}
}

func (s *Service) emitDocumentCountChange(ctx context.Context, projectAlias string) {
	if s.eventBus == nil {
		return
	}

	proj, err := s.projectCache.GetByAlias(ctx, projectAlias)
	if err != nil {
		logger.WithError(err).WithField("alias", projectAlias).Warn("failed to get project for count event")
		return
	}

	var count int
	err = s.db.QueryRowContext(ctx,
		`SELECT doc_count FROM v_project_doc_counts WHERE id = ?`,
		proj.ID).Scan(&count)

	if err == sql.ErrNoRows {
		count = 0
	} else if err != nil {
		logger.WithField("projectID", proj.ID).WithError(err).Warn("failed to get count for event")
		return
	}

	s.emitEvent(events.EntryCountChanged, map[string]any{
		"projectId": proj.ID,
		"count":     count,
	})
}

type SaveRequest struct {
	Path         string
	ProjectAlias string
	Title        string
	Kind         string
	Blocks       []BlockNoteBlock
	Scene        json.RawMessage
	// Assets maps an Excalidraw fileId -> vault ref ("/assets/{alias}/{hash}{ext}")
	// for canvas documents. Persisted into DocumentFile.Assets so the indexer can
	// link these images in doc_asset; without it canvas images are never linked
	// and are treated as orphans by asset GC.
	Assets       map[string]string
	Tags         []string
	ExpectedHash string
	// Recreate writes Path back after the file was deleted outside the app,
	// keeping the same path so open panes, recents and links stay valid.
	Recreate bool
}

var ErrConflict = errors.New("ERR_CONFLICT: document was modified externally")

func (s *Service) Save(ctx context.Context, req SaveRequest) (string, error) {
	// A pull or rebase rewrites the working tree and an abort resets it, so a
	// save landing mid-operation would be lost; wait for the git operation.
	releaseGit := s.gitLock.HoldShared()
	defer releaseGit()

	// Serialize Save operations to prevent race conditions where concurrent saves
	// can cause file write conflicts and FK constraint errors during IndexDocument.
	// This ensures that WriteFile and IndexDocument are atomic with respect to each other.
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	if err := project.ValidateAlias(strings.TrimSpace(req.ProjectAlias)); err != nil {
		return "", fmt.Errorf("invalid project_alias: %w", err)
	}

	req.ProjectAlias = strings.TrimSpace(req.ProjectAlias)
	if strings.TrimSpace(req.Title) == "" {
		return "", errors.New("title is required")
	}

	isNew := req.Path == ""
	var docPath string

	if isNew && req.Recreate {
		return "", errors.New("recreate requires a path")
	}

	if isNew {
		docID := strings.ReplaceAll(uuid.New().String(), "-", "")[:12]
		aliasSlug := strings.TrimPrefix(req.ProjectAlias, "@")
		filename := fmt.Sprintf("doc-%s-%s.json", aliasSlug, docID)
		docPath = path.Join("projects", req.ProjectAlias, filename)
	} else {
		docPath = req.Path
	}

	kind := req.Kind
	if kind == "" {
		kind = DocumentKindDocument
	}

	var docFile *DocumentFile
	switch kind {
	case DocumentKindCanvas:
		docFile = NewCanvasFile(req.ProjectAlias, req.Title, req.Tags, req.Scene, req.Assets)
	case DocumentKindDocument:
		docFile = NewDocumentFile(req.ProjectAlias, req.Title, req.Tags)
		docFile.Blocks = req.Blocks
	default:
		// Kind is a closed enum: reject anything unrecognized here rather than
		// leaving docFile nil and panicking on the dereferences below (or in
		// WriteFile). Empty is already normalized to "document" above.
		return "", fmt.Errorf("unsupported document kind: %q", kind)
	}

	if req.Recreate {
		if !strings.HasPrefix(docPath, path.Join("projects", req.ProjectAlias)+"/") || !IsDocumentFileName(path.Base(docPath)) {
			return "", fmt.Errorf("recreate path %q is not a document in project %q", docPath, req.ProjectAlias)
		}
		exists, err := s.fm.FileExists(docPath)
		if err != nil {
			return "", fmt.Errorf("checking recreate target: %w", err)
		}
		if exists {
			return "", fmt.Errorf("recreate target exists: %s", docPath)
		}
	}
	creating := isNew || req.Recreate

	var existing *DocumentFile
	var oldRaw []byte
	if !creating {
		var err error
		existing, oldRaw, err = s.fm.ReadFileRaw(docPath)
		if err != nil {
			logger.WithError(err).WithField("path", docPath).Error("failed to read existing document")
			return "", fmt.Errorf("reading existing document: %w", err)
		}
		if existing.Meta.Project != req.ProjectAlias {
			return "", fmt.Errorf("project_alias %q does not match document project %q", req.ProjectAlias, existing.Meta.Project)
		}
		docFile.Meta.Created = existing.Meta.Created
		// Preserve aliases across saves: SaveRequest carries none, and the file
		// constructors reset them to an empty slice, so without this every save
		// silently wipes a document's aliases.
		docFile.Meta.Aliases = existing.Meta.Aliases
		docFile.Meta.Archived = existing.Meta.Archived

		// Refuse to silently convert a document's kind on update — canvas and
		// document files have incompatible payloads, and a flip would drop the
		// other kind's content. Legacy files predate the Kind field (empty), so
		// normalize empty to "document" before comparing; otherwise a legacy doc
		// could be flipped to canvas and have its blocks silently discarded.
		existingKind := existing.Kind
		if existingKind == "" {
			existingKind = DocumentKindDocument
		}
		if existingKind != kind {
			return "", fmt.Errorf("cannot change document kind from %q to %q", existingKind, kind)
		}

		if req.ExpectedHash != "" {
			currentHash := ComputeFileHash(existing)
			if currentHash != req.ExpectedHash {
				logger.WithFields(map[string]any{
					"path":         docPath,
					"expectedHash": req.ExpectedHash,
					"currentHash":  currentHash,
				}).Warn("document conflict detected: file was modified externally")
				return "", ErrConflict
			}
		}
	}

	// oldRaw snapshots the on-disk bytes so a failed index step can restore the
	// exact previous content instead of destroying an existing document (files
	// are the source of truth; an index error is transient).
	var docAbsPath string
	if !creating {
		var err error
		docAbsPath, err = s.vault.DocumentPath(docPath)
		if err != nil {
			return "", fmt.Errorf("resolving document path: %w", err)
		}
	}

	if err := s.fm.WriteFile(docPath, docFile); err != nil {
		logger.WithError(err).WithField("path", docPath).Error("failed to write document file")
		return "", fmt.Errorf("writing document file: %w", err)
	}

	s.noteAppWrite(docPath, docFile)

	if err := s.indexer.IndexDocumentFile(ctx, docPath, docFile); err != nil {
		logger.WithError(err).WithField("path", docPath).Error("failed to index document")
		if creating {
			_ = s.fm.DeleteFile(docPath)
		} else {
			if rerr := vault.WriteFileAtomic(docAbsPath, oldRaw, 0o600); rerr != nil {
				logger.WithError(rerr).WithField("path", docPath).Error("failed to restore previous document content after index failure")
			} else {
				s.noteAppWrite(docPath, existing)
			}
		}
		return "", fmt.Errorf("indexing document: %w", err)
	}

	projectID := req.ProjectAlias
	if proj, err := s.projectCache.GetByAlias(ctx, req.ProjectAlias); err == nil && proj != nil {
		projectID = proj.ID
	}

	if creating {
		s.emitEvent(events.EntryCreated, events.EntryCreatedData{
			Path:      docPath,
			ProjectID: projectID,
			Title:     req.Title,
		})
		s.emitDocumentCountChange(ctx, req.ProjectAlias)
	} else {
		s.emitEvent(events.EntryUpdated, events.EntryUpdatedData{
			Path:      docPath,
			ProjectID: projectID,
			Title:     req.Title,
		})
	}

	logger.WithFields(map[string]any{
		"path":    docPath,
		"project": req.ProjectAlias,
		"isNew":   isNew,
	}).Debug("document saved")

	return docPath, nil
}

// noteAppWrite tells the watcher the content now on disk so its debounced
// filesystem event is recognized as a self-write, not an external change.
// docFile must be the normalized file WriteFile serialized (or the file parsed
// from the restored bytes), so its hash matches what the watcher computes.
func (s *Service) noteAppWrite(docPath string, docFile *DocumentFile) {
	if s.watcher == nil {
		return
	}
	s.watcher.NoteAppWrite(docPath, ComputeFileHash(docFile))
}

// setArchivedFlag persists a document's archive state in its file, the source
// of truth the indexer derives doc.deleted_at from.
func (s *Service) setArchivedFlag(docPath string, archived bool) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	docFile, err := s.fm.SetArchived(docPath, archived)
	if err != nil {
		return fmt.Errorf("writing archive flag: %w", err)
	}
	s.noteAppWrite(docPath, docFile)
	return nil
}

func (s *Service) GetDocumentHash(ctx context.Context, path string) (string, error) {
	file, err := s.fm.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading document file: %w", err)
	}
	return ComputeFileHash(file), nil
}

type DocumentWithTags struct {
	*Document
	File *DocumentFile
	Tags []string
}

func (s *Service) Get(ctx context.Context, path string) (*DocumentWithTags, error) {
	logger.WithField("path", path).Debug("document Get called")

	if strings.TrimSpace(path) == "" {
		logger.Warn("document Get called with empty path")
		return nil, errors.New("path is required")
	}

	logger.WithField("path", path).Debug("fetching document metadata from database")
	doc, err := s.store.GetByPath(ctx, path)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			logger.WithField("path", path).Info("document not found in active records, attempting to include archived")
			doc, err = s.store.GetByPathIncludingDeleted(ctx, path)
			if err != nil {
				logger.WithError(err).WithField("path", path).Error("failed to get document metadata (including archived)")
				return nil, fmt.Errorf("getting document metadata: %w", err)
			}
		} else {
			logger.WithError(err).WithField("path", path).Error("failed to get document metadata")
			return nil, fmt.Errorf("getting document metadata: %w", err)
		}
	}
	logger.WithFields(map[string]any{
		"path":  path,
		"title": doc.Title,
	}).Debug("document metadata retrieved successfully")

	logger.WithField("path", path).Debug("reading document file from disk")
	file, err := s.fm.ReadFile(path)
	if err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to read document file")
		return nil, fmt.Errorf("reading document file: %w", err)
	}
	logger.WithFields(map[string]any{
		"path":        path,
		"blocksCount": len(file.Blocks),
		"tagsCount":   len(file.Meta.Tags),
	}).Debug("document file read successfully")

	accessedProjectID := doc.ProjectAlias
	if proj, err := s.projectCache.GetByAlias(ctx, doc.ProjectAlias); err == nil && proj != nil {
		accessedProjectID = proj.ID
	}
	s.emitEvent(events.EntryAccessed, map[string]any{
		"path":      path,
		"projectId": accessedProjectID,
		"title":     doc.Title,
	})

	logger.WithFields(map[string]any{
		"path":  path,
		"title": doc.Title,
	}).Debug("document Get completed successfully")

	return &DocumentWithTags{
		Document: doc,
		File:     file,
		Tags:     file.Meta.Tags,
	}, nil
}

// previewMaxBlocks caps how many blocks the finder preview renders, so a very
// large note doesn't make the read-only preview editor sluggish. Notes are
// rarely this long; the cap is a safety valve, not a common path.
const previewMaxBlocks = 400

// Preview returns a document's BlockNote blocks as a JSON string, for the
// global-search finder's read-only preview (rendered with the same editor the
// app uses). It reads the file directly instead of going through Get, so
// previewing a result never emits an "entry accessed" event or pollutes the
// recent-documents list.
func (s *Service) Preview(ctx context.Context, path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is required")
	}

	file, err := s.fm.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading document file: %w", err)
	}

	// Canvas docs carry no blocks, so marshaling file.Blocks (nil) would yield the
	// literal "null" and break the finder's BlockNote preview. Return an empty
	// block array so it renders cleanly instead.
	if file.Kind == DocumentKindCanvas {
		return "[]", nil
	}

	blocks := file.Blocks
	if len(blocks) > previewMaxBlocks {
		blocks = blocks[:previewMaxBlocks]
	}

	data, err := json.Marshal(blocks)
	if err != nil {
		return "", fmt.Errorf("marshaling document blocks: %w", err)
	}

	return string(data), nil
}

func (s *Service) ListByProject(ctx context.Context, projectAlias string, includeArchived bool, limit, offset int) ([]*Document, error) {
	projectAlias = strings.TrimSpace(projectAlias)
	if err := project.ValidateAlias(projectAlias); err != nil {
		return nil, fmt.Errorf("invalid project_alias: %w", err)
	}

	if limit < 0 || offset < 0 {
		return nil, fmt.Errorf("invalid pagination: limit=%d offset=%d", limit, offset)
	}

	filters := &GetFilters{
		ProjectAlias:   &projectAlias,
		IncludeDeleted: includeArchived,
		Limit:          limit,
		Offset:         offset,
	}

	docs, err := s.store.Get(ctx, filters)
	if err != nil {
		logger.WithError(err).WithField("projectAlias", projectAlias).Error("failed to list documents")
		return nil, fmt.Errorf("listing documents: %w", err)
	}

	cleanedAliases := make(map[string]struct{})
	filtered := make([]*Document, 0, len(docs))
	for _, doc := range docs {
		exists, existsErr := s.fm.FileExists(doc.Path)
		if existsErr != nil {
			logger.WithError(existsErr).WithField("path", doc.Path).Warn("failed to verify document file existence")
			filtered = append(filtered, doc)
			continue
		}
		if exists {
			filtered = append(filtered, doc)
			continue
		}

		logger.WithFields(map[string]any{
			"path":         doc.Path,
			"projectAlias": doc.ProjectAlias,
		}).Warn("document metadata exists but file is missing; pruning stale record")

		if err := s.store.HardDelete(ctx, doc.Path); err != nil {
			logger.WithError(err).WithField("path", doc.Path).Warn("failed to prune stale document metadata")
			continue
		}

		if err := s.indexer.RemoveDocument(ctx, doc.Path); err != nil {
			logger.WithError(err).WithField("path", doc.Path).Warn("failed to remove stale document from index")
		}

		cleanedAliases[doc.ProjectAlias] = struct{}{}
	}
	result := filtered

	s.emitEvent(events.EntryListAccessed, map[string]any{
		"projectId": projectAlias,
		"count":     len(result),
		"limit":     limit,
		"offset":    offset,
	})

	for alias := range cleanedAliases {
		s.emitDocumentCountChange(ctx, alias)
	}

	return result, nil
}

// ListRecent returns the most recently modified documents across all projects,
// newest first. It backs the global finder's empty-query state so the finder
// surfaces the vault immediately instead of only documents opened this session.
// Missing files are skipped read-only (no pruning) since this runs on every
// finder open.
func (s *Service) ListRecent(ctx context.Context, limit int) ([]*Document, error) {
	if limit <= 0 {
		limit = 50
	}

	docs, err := s.store.Get(ctx, &GetFilters{
		IncludeDeleted: false,
		OrderByUpdated: true,
		Limit:          limit,
	})
	if err != nil {
		logger.WithError(err).Error("failed to list recent documents")
		return nil, fmt.Errorf("listing recent documents: %w", err)
	}

	result := make([]*Document, 0, len(docs))
	for _, doc := range docs {
		exists, existsErr := s.fm.FileExists(doc.Path)
		if existsErr != nil {
			logger.WithError(existsErr).WithField("path", doc.Path).Warn("failed to verify document file existence")
			result = append(result, doc)
			continue
		}
		if exists {
			result = append(result, doc)
		}
	}

	return result, nil
}

func (s *Service) SoftDelete(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is required")
	}

	doc, err := s.store.GetByPath(ctx, path)
	if err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to get document for deletion")
		return fmt.Errorf("getting document: %w", err)
	}

	if err := s.setArchivedFlag(path, true); err != nil {
		return err
	}

	if err := s.store.SoftDelete(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to soft delete document")
		return fmt.Errorf("soft deleting document: %w", err)
	}

	if err := s.indexer.RemoveDocument(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Warn("failed to remove from index")
	}

	deletedProjectID := doc.ProjectAlias
	if proj, err := s.projectCache.GetByAlias(ctx, doc.ProjectAlias); err == nil && proj != nil {
		deletedProjectID = proj.ID
	}
	s.emitEvent(events.EntryDeleted, events.EntryDeletedData{
		Path:      path,
		ProjectID: deletedProjectID,
	})
	s.emitDocumentCountChange(ctx, doc.ProjectAlias)

	logger.WithFields(map[string]any{
		"path":    path,
		"project": doc.ProjectAlias,
	}).Info("document soft deleted")

	return nil
}

func (s *Service) Restore(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is required")
	}

	doc, err := s.store.GetByPathIncludingDeleted(ctx, path)
	if err != nil {
		return fmt.Errorf("getting document: %w", err)
	}
	if doc.DeletedAt == "" {
		return fmt.Errorf("document not found or not deleted: %s", path)
	}

	if err := s.setArchivedFlag(path, false); err != nil {
		return err
	}

	if err := s.store.Restore(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to restore document")
		return fmt.Errorf("restoring document: %w", err)
	}

	if err := s.indexer.ReindexDocument(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Warn("failed to reindex")
	}

	restoredProjectID := doc.ProjectAlias
	if proj, err := s.projectCache.GetByAlias(ctx, doc.ProjectAlias); err == nil && proj != nil {
		restoredProjectID = proj.ID
	}
	s.emitEvent(events.EntryRestored, events.EntryRestoredData{
		Path:      path,
		ProjectID: restoredProjectID,
	})
	s.emitDocumentCountChange(ctx, doc.ProjectAlias)

	logger.WithFields(map[string]any{
		"path":    path,
		"project": doc.ProjectAlias,
	}).Info("document restored")

	return nil
}

func (s *Service) SoftDeleteByProject(ctx context.Context, projectAlias string) error {
	projectAlias = strings.TrimSpace(projectAlias)
	if err := project.ValidateAlias(projectAlias); err != nil {
		return fmt.Errorf("invalid project_alias: %w", err)
	}

	docs, err := s.store.Get(ctx, &GetFilters{ProjectAlias: &projectAlias})
	if err != nil {
		return fmt.Errorf("listing project documents: %w", err)
	}
	for _, doc := range docs {
		if err := s.setArchivedFlag(doc.Path, true); err != nil {
			if errors.Is(err, ErrNotFound) {
				logger.WithField("path", doc.Path).Warn("document file missing; archiving row only, the next scan prunes it")
				continue
			}
			return fmt.Errorf("archiving %s: %w", doc.Path, err)
		}
	}

	if err := s.store.SoftDeleteByProject(ctx, projectAlias); err != nil {
		logger.WithError(err).WithField("projectAlias", projectAlias).Error("failed to soft delete documents by project")
		return fmt.Errorf("soft deleting documents by project: %w", err)
	}

	logger.WithField("projectAlias", projectAlias).Info("documents soft deleted by project")

	return nil
}

func (s *Service) RestoreByProject(ctx context.Context, projectAlias string) error {
	projectAlias = strings.TrimSpace(projectAlias)
	if err := project.ValidateAlias(projectAlias); err != nil {
		return fmt.Errorf("invalid project_alias: %w", err)
	}

	paths, err := s.store.ListPathsArchivedWithProject(ctx, projectAlias)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := s.Restore(ctx, path); err != nil {
			if errors.Is(err, ErrNotFound) {
				logger.WithField("path", path).Warn("document file missing; leaving row archived, the next scan prunes it")
				continue
			}
			return fmt.Errorf("restoring %s: %w", path, err)
		}
	}

	logger.WithField("projectAlias", projectAlias).Info("documents restored by project")

	return nil
}

func (s *Service) HardDelete(ctx context.Context, path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("path is required")
	}

	doc, err := s.store.GetByPathIncludingDeleted(ctx, path)
	if err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to get document for hard deletion")
		return fmt.Errorf("getting document: %w", err)
	}

	if err := s.fm.DeleteFile(path); err != nil {
		if errors.Is(err, ErrNotFound) {
			logger.WithField("path", path).Warn("document file already missing; removing metadata only")
		} else {
			logger.WithError(err).WithField("path", path).Error("failed to delete document file from vault")
			return fmt.Errorf("deleting document file: %w", err)
		}
	}

	if err := s.store.HardDelete(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Error("failed to hard delete document from database")
		return fmt.Errorf("hard deleting document from database: %w", err)
	}

	if err := s.indexer.RemoveDocument(ctx, path); err != nil {
		logger.WithError(err).WithField("path", path).Warn("failed to remove from index")
	}

	deletedProjectID := doc.ProjectAlias
	if proj, err := s.projectCache.GetByAlias(ctx, doc.ProjectAlias); err == nil && proj != nil {
		deletedProjectID = proj.ID
	}

	s.emitEvent(events.EntryDeleted, events.EntryDeletedData{
		Path:      path,
		ProjectID: deletedProjectID,
		Hard:      true,
	})
	s.emitDocumentCountChange(ctx, doc.ProjectAlias)

	logger.WithFields(map[string]any{
		"path":    path,
		"project": doc.ProjectAlias,
	}).Info("document hard deleted")

	return nil
}

func (s *Service) HardDeleteBatch(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return errors.New("paths list cannot be empty")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	deletedDocs := make(map[string]*Document)
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("invalid empty path in batch")
		}

		doc, err := s.store.GetByPathIncludingDeletedTx(ctx, tx, path)
		if err != nil {
			logger.WithError(err).WithField("path", path).Error("failed to get document for batch hard deletion")
			return fmt.Errorf("getting document %s: %w", path, err)
		}
		deletedDocs[path] = doc
	}

	staged, err := s.stageDeletes(paths)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			restoreStaged(staged)
		}
	}()

	for _, path := range paths {
		if err := s.store.HardDeleteTx(ctx, tx, path); err != nil {
			logger.WithError(err).WithField("path", path).Error("failed to hard delete document from database in batch")
			return fmt.Errorf("hard deleting document %s from database: %w", path, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	committed = true

	for _, sd := range staged {
		if err := os.Remove(sd.staged); err != nil {
			logger.WithError(err).WithField("path", sd.staged).Error("failed to remove staged document file after batch hard delete")
		}
	}

	for _, path := range paths {
		if err := s.indexer.RemoveDocument(ctx, path); err != nil {
			logger.WithError(err).WithField("path", path).Warn("failed to remove from index in batch")
		}

		if doc, ok := deletedDocs[path]; ok {
			deletedProjectID := doc.ProjectAlias
			if proj, err := s.projectCache.GetByAlias(ctx, doc.ProjectAlias); err == nil && proj != nil {
				deletedProjectID = proj.ID
			}

			s.emitEvent(events.EntryDeleted, events.EntryDeletedData{
				Path:      path,
				ProjectID: deletedProjectID,
				Hard:      true,
			})
			s.emitDocumentCountChange(ctx, doc.ProjectAlias)
		}
	}

	logger.WithField("count", len(paths)).Info("documents hard deleted in batch")

	return nil
}

type stagedDelete struct {
	abs    string
	staged string
}

// stageDeletes renames each document file aside so a batch never unlinks a file
// before its rows commit. On error every file already moved is put back.
func (s *Service) stageDeletes(paths []string) ([]stagedDelete, error) {
	var staged []stagedDelete
	fail := func(err error) ([]stagedDelete, error) {
		restoreStaged(staged)
		return nil, err
	}
	for _, p := range paths {
		abs, err := s.vault.DocumentPath(p)
		if err != nil {
			return fail(fmt.Errorf("resolving document file %s: %w", p, err))
		}
		info, err := os.Lstat(abs)
		if errors.Is(err, fs.ErrNotExist) {
			logger.WithField("path", p).Warn("document file already missing; removing metadata only")
			continue
		}
		if err != nil {
			return fail(fmt.Errorf("checking document file %s: %w", p, err))
		}
		if info.IsDir() {
			return fail(fmt.Errorf("document file %s is a directory", p))
		}
		tmp := filepath.Join(filepath.Dir(abs), ".tmp-delete-"+filepath.Base(abs)+".tmp")
		if err := os.Rename(abs, tmp); err != nil {
			return fail(fmt.Errorf("staging document file %s for deletion: %w", p, err))
		}
		staged = append(staged, stagedDelete{abs: abs, staged: tmp})
	}
	return staged, nil
}

func restoreStaged(staged []stagedDelete) {
	for _, sd := range staged {
		if err := os.Rename(sd.staged, sd.abs); err != nil {
			logger.WithError(err).WithField("path", sd.abs).Error("failed to restore staged document file")
		}
	}
}

func (s *Service) HardDeleteByProject(ctx context.Context, projectAlias string) error {
	projectAlias = strings.TrimSpace(projectAlias)
	if err := project.ValidateAlias(projectAlias); err != nil {
		return fmt.Errorf("invalid project_alias: %w", err)
	}

	filters := &GetFilters{
		ProjectAlias:   &projectAlias,
		IncludeDeleted: true,
	}

	docs, err := s.store.Get(ctx, filters)
	if err != nil {
		logger.WithError(err).WithField("projectAlias", projectAlias).Error("failed to get documents for hard deletion by project")
		return fmt.Errorf("getting documents by project: %w", err)
	}

	if len(docs) == 0 {
		logger.WithField("projectAlias", projectAlias).Info("no documents to hard delete for project")
		return nil
	}

	var paths []string
	for _, doc := range docs {
		paths = append(paths, doc.Path)
	}

	if err := s.HardDeleteBatch(ctx, paths); err != nil {
		logger.WithError(err).WithField("projectAlias", projectAlias).Error("failed to hard delete documents by project")
		return fmt.Errorf("hard deleting documents by project: %w", err)
	}

	logger.WithFields(map[string]any{
		"projectAlias": projectAlias,
		"count":        len(paths),
	}).Info("all documents hard deleted for project")

	return nil
}

func (s *Service) MoveToProject(ctx context.Context, docPath string, targetAlias string) (string, error) {
	docPath = strings.TrimSpace(docPath)
	if docPath == "" {
		return "", errors.New("path is required")
	}

	targetAlias = strings.TrimSpace(targetAlias)
	if err := project.ValidateAlias(targetAlias); err != nil {
		return "", fmt.Errorf("invalid target alias: %w", err)
	}

	if _, err := s.projectCache.GetByAlias(ctx, targetAlias); err != nil {
		return "", fmt.Errorf("target project not found: %w", err)
	}

	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	docFile, err := s.fm.ReadFile(docPath)
	if err != nil {
		return "", fmt.Errorf("reading document: %w", err)
	}

	doc, err := s.store.GetByPath(ctx, docPath)
	if err != nil {
		return "", fmt.Errorf("getting document: %w", err)
	}

	if doc.ProjectAlias == targetAlias {
		return "", errors.New("document is already in the target project")
	}

	sourceAlias := doc.ProjectAlias
	newPath := path.Join("projects", targetAlias, path.Base(docPath))

	exists, err := s.fm.FileExists(newPath)
	if err != nil {
		return "", fmt.Errorf("checking target path: %w", err)
	}
	if exists {
		return "", fmt.Errorf("target path already exists: %s", newPath)
	}

	if err := s.relocateAssets(docFile, sourceAlias, targetAlias); err != nil {
		return "", err
	}

	docFile.Meta.Project = targetAlias
	docFile.Meta.Updated = time.Now()

	if err := s.fm.WriteFile(newPath, docFile); err != nil {
		return "", fmt.Errorf("writing document: %w", err)
	}
	s.noteAppWrite(newPath, docFile)

	// The new path is indexed before the old row is dropped so its asset links
	// never reach zero; any failure from here on leaves a duplicate, not a loss.
	if err := s.indexer.IndexDocument(ctx, newPath); err != nil {
		_ = s.fm.DeleteFile(newPath)
		return "", fmt.Errorf("indexing document: %w", err)
	}

	if err := s.fm.DeleteFile(docPath); err != nil && !errors.Is(err, ErrNotFound) {
		return "", fmt.Errorf("deleting old document file: %w", err)
	}

	if err := s.store.HardDelete(ctx, docPath); err != nil {
		return "", fmt.Errorf("deleting old document record: %w", err)
	}

	if err := s.indexer.RemoveDocument(ctx, docPath); err != nil {
		logger.WithError(err).WithField("path", docPath).Warn("failed to remove old path from index")
	}

	fromProjectID := sourceAlias
	if proj, err := s.projectCache.GetByAlias(ctx, sourceAlias); err == nil && proj != nil {
		fromProjectID = proj.ID
	}
	toProjectID := targetAlias
	if proj, err := s.projectCache.GetByAlias(ctx, targetAlias); err == nil && proj != nil {
		toProjectID = proj.ID
	}

	s.emitEvent(events.EntryMoved, events.EntryMovedData{
		Path:          docPath,
		NewPath:       newPath,
		FromProjectID: fromProjectID,
		ToProjectID:   toProjectID,
	})
	s.emitDocumentCountChange(ctx, sourceAlias)
	s.emitDocumentCountChange(ctx, targetAlias)

	logger.WithFields(map[string]any{
		"path":        docPath,
		"newPath":     newPath,
		"fromProject": sourceAlias,
		"toProject":   targetAlias,
	}).Info("document moved to project")

	return newPath, nil
}

// relocateAssets copies every asset the document references in the source
// project into the target project and rewrites its refs, because asset refs
// embed the project alias and the source project's assets dir can be deleted.
func (s *Service) relocateAssets(docFile *DocumentFile, sourceAlias, targetAlias string) error {
	prefix := "/assets/" + sourceAlias + "/"
	relocate := func(ref string) (string, error) {
		if !strings.HasPrefix(ref, prefix) {
			return ref, nil
		}
		hash, ext, err := asset.ParseAssetRef(ref)
		if err != nil {
			return "", fmt.Errorf("parsing asset ref %q: %w", ref, err)
		}
		data, err := asset.ReadAsset(s.vault, sourceAlias, hash, ext)
		if err != nil {
			return "", fmt.Errorf("reading asset %q: %w", ref, err)
		}
		if _, err := asset.WriteAsset(s.vault, targetAlias, data, ext); err != nil {
			return "", fmt.Errorf("copying asset %q: %w", ref, err)
		}
		return "/assets/" + targetAlias + "/" + hash + ext, nil
	}

	var walk func(blocks []BlockNoteBlock) error
	walk = func(blocks []BlockNoteBlock) error {
		for _, block := range blocks {
			if url, ok := block.Props["url"].(string); ok {
				rewritten, err := relocate(url)
				if err != nil {
					return err
				}
				block.Props["url"] = rewritten
			}
			if err := walk(block.Children); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(docFile.Blocks); err != nil {
		return err
	}

	for fileID, ref := range docFile.Assets {
		rewritten, err := relocate(ref)
		if err != nil {
			return err
		}
		docFile.Assets[fileID] = rewritten
	}

	return nil
}

// ExportDocument exports a single document to markdown format
func (s *Service) ExportDocument(ctx context.Context, req ExportDocumentRequest) error {
	logger.WithFields(map[string]any{
		"documentPath": req.DocumentPath,
		"outputPath":   req.OutputPath,
	}).Info("service ExportDocument called")

	exporter := NewExporter(s.vault)
	if err := exporter.ExportDocument(req); err != nil {
		logger.WithError(err).WithFields(map[string]any{
			"documentPath": req.DocumentPath,
			"outputPath":   req.OutputPath,
		}).Error("failed to export document")
		return fmt.Errorf("exporting document: %w", err)
	}

	logger.WithFields(map[string]any{
		"documentPath": req.DocumentPath,
		"outputPath":   req.OutputPath,
	}).Info("document exported successfully")

	return nil
}

// ExportProject exports all documents in a project to markdown format
func (s *Service) ExportProject(ctx context.Context, req ExportProjectRequest) error {
	logger.WithFields(map[string]any{
		"projectAlias": req.ProjectAlias,
		"outputDir":    req.OutputDir,
	}).Info("service ExportProject called")

	// Validate project alias
	if err := project.ValidateAlias(strings.TrimSpace(req.ProjectAlias)); err != nil {
		return fmt.Errorf("invalid project_alias: %w", err)
	}

	exporter := NewExporter(s.vault)
	if err := exporter.ExportProject(req); err != nil {
		logger.WithError(err).WithFields(map[string]any{
			"projectAlias": req.ProjectAlias,
			"outputDir":    req.OutputDir,
		}).Error("failed to export project")
		return fmt.Errorf("exporting project: %w", err)
	}

	logger.WithFields(map[string]any{
		"projectAlias": req.ProjectAlias,
		"outputDir":    req.OutputDir,
	}).Info("project exported successfully")

	return nil
}
