// Package indexer provides document indexing and file system watching functionality.
package indexer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"yanta/internal/asset"
	"yanta/internal/config"
	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/journal"
	"yanta/internal/link"
	"yanta/internal/logger"
	"yanta/internal/project"
	"yanta/internal/search"
	"yanta/internal/strutil"
	"yanta/internal/tag"
	"yanta/internal/vault"

	"github.com/google/uuid"
)

type Indexer struct {
	db           *sql.DB
	vault        *vault.Vault
	docStore     *document.Store
	projectStore *project.Store
	ftsStore     *search.Store
	tagStore     *tag.Store
	linkStore    *link.Store
	assetStore   *asset.Store
	parser       *document.Parser
	syncManager  *git.SyncManager
	eventBus     *events.EventBus
}

func New(
	db *sql.DB,
	v *vault.Vault,
	docStore *document.Store,
	projectStore *project.Store,
	ftsStore *search.Store,
	tagStore *tag.Store,
	linkStore *link.Store,
	assetStore *asset.Store,
	syncManager *git.SyncManager,
	eventBus *events.EventBus,
) *Indexer {
	return &Indexer{
		db:           db,
		vault:        v,
		docStore:     docStore,
		projectStore: projectStore,
		ftsStore:     ftsStore,
		tagStore:     tagStore,
		linkStore:    linkStore,
		assetStore:   assetStore,
		parser:       document.NewParser(),
		syncManager:  syncManager,
		eventBus:     eventBus,
	}
}

// ScanAndIndexProjects syncs project rows with the project directories in the
// vault. Directories whose name is not a valid alias, or whose .project.json is
// unreadable or names another alias, are synced content the app cannot trust:
// they are logged and skipped, and returned as "projects/<dir>" paths.
func (idx *Indexer) ScanAndIndexProjects(ctx context.Context) ([]string, error) {
	projectsPath := filepath.Join(idx.vault.RootPath(), "projects")

	entries, err := os.ReadDir(projectsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading projects directory: %w", err)
	}

	var skipped []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		projectAlias := entry.Name()

		if !strings.HasPrefix(projectAlias, "@") {
			continue
		}

		if err := project.ValidateAlias(projectAlias); err != nil {
			logger.Warnf("skipping project directory %s: %v", projectAlias, err)
			skipped = append(skipped, "projects/"+projectAlias)
			continue
		}

		existing, err := idx.projectStore.GetByAlias(ctx, projectAlias)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("looking up project %s: %w", projectAlias, err)
		}
		var archivedRow *project.Project
		if existing == nil {
			archivedOnly := true
			archived, err := idx.projectStore.Get(ctx, &project.GetFilters{Alias: &projectAlias, Archived: &archivedOnly})
			if err != nil {
				return nil, fmt.Errorf("looking up archived project %s: %w", projectAlias, err)
			}
			if len(archived) > 0 {
				archivedRow = archived[0]
			}
		}

		if idx.vault.ProjectMetadataExists(projectAlias) {
			metadata, err := idx.vault.ReadProjectMetadata(projectAlias)
			if err != nil {
				logger.Warnf("skipping project directory %s: %v", projectAlias, err)
				skipped = append(skipped, "projects/"+projectAlias)
				continue
			}

			if archivedRow != nil {
				if metadata.Archived {
					continue
				}
				if err := idx.projectStore.Restore(ctx, archivedRow.ID); err != nil {
					return nil, fmt.Errorf("restoring project %s: %w", projectAlias, err)
				}
				existing = archivedRow
			}

			if existing != nil && metadata.Archived {
				if err := idx.projectStore.SoftDelete(ctx, existing.ID); err != nil {
					return nil, fmt.Errorf("archiving project %s: %w", projectAlias, err)
				}
				continue
			}

			if existing != nil {
				if existing.Name != metadata.Name || existing.StartDate != metadata.StartDate || existing.EndDate != metadata.EndDate {
					existing.Name = metadata.Name
					existing.StartDate = metadata.StartDate
					existing.EndDate = metadata.EndDate
					existing.UpdatedAt = time.Now().Format(time.RFC3339)
					if _, err := idx.projectStore.Update(ctx, existing); err != nil {
						return nil, fmt.Errorf("updating project %s: %w", projectAlias, err)
					}
				}
			} else {
				p := &project.Project{
					ID:        uuid.New().String(),
					Name:      metadata.Name,
					Alias:     projectAlias,
					StartDate: metadata.StartDate,
					EndDate:   metadata.EndDate,
					CreatedAt: metadata.CreatedAt,
					UpdatedAt: metadata.UpdatedAt,
					DeletedAt: "",
				}
				if _, err := idx.projectStore.Create(ctx, p); err != nil {
					return nil, fmt.Errorf("creating project %s: %w", projectAlias, err)
				}
				if metadata.Archived {
					if err := idx.projectStore.SoftDelete(ctx, p.ID); err != nil {
						return nil, fmt.Errorf("archiving project %s: %w", projectAlias, err)
					}
				}
			}
		} else {
			if existing == nil && archivedRow == nil {
				aliasWithoutAt := strings.TrimPrefix(projectAlias, "@")
				name := strings.ReplaceAll(aliasWithoutAt, "-", " ")
				name = strutil.ToTitle(name)

				p := &project.Project{
					ID:        uuid.New().String(),
					Name:      name,
					Alias:     projectAlias,
					StartDate: "",
					EndDate:   "",
					CreatedAt: time.Now().Format(time.RFC3339),
					UpdatedAt: time.Now().Format(time.RFC3339),
					DeletedAt: "",
				}
				if _, err := idx.projectStore.Create(ctx, p); err != nil {
					return nil, fmt.Errorf("creating project %s: %w", projectAlias, err)
				}

				metadata := &vault.ProjectMetadata{
					Alias:     p.Alias,
					Name:      p.Name,
					StartDate: p.StartDate,
					EndDate:   p.EndDate,
					CreatedAt: p.CreatedAt,
					UpdatedAt: p.UpdatedAt,
				}
				if err := idx.vault.WriteProjectMetadata(metadata); err != nil {
					return nil, fmt.Errorf("writing metadata for %s: %w", projectAlias, err)
				}
			}
		}
	}

	return skipped, nil
}

// ScanAndIndexVault scans the vault directory and indexes all documents.
// It returns the paths of any corrupt/unreadable files that were skipped,
// so callers can surface a warning to the user. The scan never aborts on a
// single corrupt file — all healthy files are indexed regardless.
func (idx *Indexer) ScanAndIndexVault(ctx context.Context) ([]string, error) {
	skippedProjects, err := idx.ScanAndIndexProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("scanning projects: %w", err)
	}
	skippedDirs := make(map[string]bool, len(skippedProjects))
	for _, p := range skippedProjects {
		skippedDirs[path.Base(p)] = true
	}

	projectsPath := filepath.Join(idx.vault.RootPath(), "projects")

	entries, err := os.ReadDir(projectsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading projects directory: %w", err)
	}

	var docPaths []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		projectAlias := entry.Name()

		if !strings.HasPrefix(projectAlias, "@") || skippedDirs[projectAlias] {
			continue
		}

		projectPath := filepath.Join(projectsPath, projectAlias)

		docEntries, err := os.ReadDir(projectPath)
		if err != nil {
			continue
		}

		for _, docEntry := range docEntries {
			if docEntry.IsDir() || !document.IsDocumentFileName(docEntry.Name()) {
				continue
			}

			relativePath := vault.NormalizeDocumentPath(filepath.Join("projects", projectAlias, docEntry.Name()))

			if relativePath == "" {
				continue
			}

			docPaths = append(docPaths, relativePath)
		}
	}

	total := len(docPaths)
	idx.emitProgress(0, total, "Indexing documents...")

	corruptPaths := skippedProjects
	for i, docPath := range docPaths {
		if !idx.unchangedSinceIndexed(ctx, docPath) {
			if err := idx.IndexDocument(ctx, docPath); err != nil {
				if !errors.Is(err, document.ErrCorrupted) {
					return nil, fmt.Errorf("indexing document %s: %w", docPath, err)
				}

				logger.Warnf("skipping corrupt document %s: %v", docPath, err)
				corruptPaths = append(corruptPaths, docPath)
				continue
			}
		}

		if (i+1)%10 == 0 || i == total-1 {
			idx.emitProgress(i+1, total, fmt.Sprintf("Indexed %d/%d documents", i+1, total))
		}
	}

	if err := idx.pruneMissingDocuments(ctx); err != nil {
		return nil, fmt.Errorf("pruning missing documents: %w", err)
	}

	// Index all journals
	if err := idx.IndexAllJournals(ctx); err != nil {
		logger.Warnf("failed to index journals: %v", err)
	}

	return corruptPaths, nil
}

const archiveBackfillKey = "archive_backfill_pending"

// BackfillArchiveFlags runs once after the upgrade that moved archive state into
// the vault files: it writes archived:true into the file of every doc and
// project the DB still holds as archived. It must run before the first vault
// scan, which derives archive state from the files.
func (idx *Indexer) BackfillArchiveFlags(ctx context.Context) error {
	var pending string
	err := idx.db.QueryRowContext(ctx, "SELECT value FROM kv WHERE key = ?", archiveBackfillKey).Scan(&pending)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading backfill marker: %w", err)
	}

	docs, err := idx.docStore.Get(ctx, &document.GetFilters{IncludeDeleted: true})
	if err != nil {
		return fmt.Errorf("listing documents: %w", err)
	}
	writer := document.NewFileWriter(idx.vault)
	for _, d := range docs {
		if d.DeletedAt == "" {
			continue
		}
		if _, err := writer.SetArchived(d.Path, true); err != nil {
			if errors.Is(err, document.ErrNotFound) || errors.Is(err, document.ErrCorrupted) {
				logger.Warnf("cannot persist archive flag for %s: %v", d.Path, err)
				continue
			}
			return fmt.Errorf("archiving %s: %w", d.Path, err)
		}
	}

	archivedOnly := true
	projects, err := idx.projectStore.Get(ctx, &project.GetFilters{Archived: &archivedOnly})
	if err != nil {
		return fmt.Errorf("listing archived projects: %w", err)
	}
	for _, p := range projects {
		if idx.vault.ProjectMetadataExists(p.Alias) {
			if err := idx.vault.SetProjectArchived(p.Alias, true); err != nil {
				return fmt.Errorf("archiving project %s: %w", p.Alias, err)
			}
			continue
		}
		if err := idx.vault.WriteProjectMetadata(&vault.ProjectMetadata{
			Alias:     p.Alias,
			Name:      p.Name,
			StartDate: p.StartDate,
			EndDate:   p.EndDate,
			CreatedAt: p.CreatedAt,
			UpdatedAt: p.UpdatedAt,
			Archived:  true,
		}); err != nil {
			return fmt.Errorf("writing metadata for archived project %s: %w", p.Alias, err)
		}
	}

	if _, err := idx.db.ExecContext(ctx, "DELETE FROM kv WHERE key = ?", archiveBackfillKey); err != nil {
		return fmt.Errorf("clearing backfill marker: %w", err)
	}
	return nil
}

// unchangedSinceIndexed reports whether docPath's row already records the
// file's current mtime and size. Any lookup failure reports false so the caller
// indexes the file and surfaces the error there.
func (idx *Indexer) unchangedSinceIndexed(ctx context.Context, docPath string) bool {
	full, err := idx.vault.DocumentPath(docPath)
	if err != nil {
		return false
	}
	st, err := os.Stat(full)
	if err != nil {
		return false
	}
	row, err := idx.docStore.GetByPathIncludingDeleted(ctx, docPath)
	if err != nil {
		return false
	}
	return row.ModificationTime == st.ModTime().UnixNano() && row.Size == st.Size()
}

// pruneMissingDocuments stats each row's file instead of comparing against the
// scanned set, so a document created while the scan was running is kept.
func (idx *Indexer) pruneMissingDocuments(ctx context.Context) error {
	docs, err := idx.docStore.Get(ctx, &document.GetFilters{IncludeDeleted: true})
	if err != nil {
		return fmt.Errorf("listing documents: %w", err)
	}

	for _, d := range docs {
		full, err := idx.vault.DocumentPath(d.Path)
		if err != nil {
			return fmt.Errorf("resolving path %s: %w", d.Path, err)
		}
		_, statErr := os.Stat(full)
		if statErr == nil {
			continue
		}
		if !os.IsNotExist(statErr) {
			return fmt.Errorf("stating %s: %w", d.Path, statErr)
		}
		if err := idx.RemoveDocumentCompletely(ctx, d.Path); err != nil {
			return fmt.Errorf("removing %s: %w", d.Path, err)
		}
	}

	return nil
}

func (idx *Indexer) emitProgress(current, total int, message string) {
	if idx.eventBus != nil {
		idx.eventBus.Emit(events.ReindexProgress, map[string]any{
			"current": current,
			"total":   total,
			"message": message,
		})
	}
}

func (idx *Indexer) IndexDocument(ctx context.Context, docPath string) error {
	reader := document.NewFileReader(idx.vault)
	docFile, err := reader.ReadFile(docPath)
	if err != nil {
		return fmt.Errorf("reading document file: %w", err)
	}
	return idx.IndexDocumentFile(ctx, docPath, docFile)
}

// IndexDocumentFile indexes docFile, which must be the parsed content currently
// on disk at docPath.
func (idx *Indexer) IndexDocumentFile(ctx context.Context, docPath string, docFile *document.DocumentFile) error {
	if strings.Contains(docPath, `\`) {
		return fmt.Errorf("document key %q contains a backslash; keys must use forward slashes", docPath)
	}
	if folder := path.Base(path.Dir(docPath)); docFile.Meta.Project != folder {
		return fmt.Errorf("%w: meta.project %q does not match folder %q", document.ErrCorrupted, docFile.Meta.Project, folder)
	}

	fullPath, err := idx.vault.DocumentPath(docPath)
	if err != nil {
		return fmt.Errorf("getting document full path: %w", err)
	}

	stat, err := os.Stat(fullPath)
	if err != nil {
		return fmt.Errorf("stating document file: %w", err)
	}

	content, err := idx.parser.Parse(docFile)
	if err != nil {
		return fmt.Errorf("parsing document blocks: %w", err)
	}

	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	kind := docFile.Kind
	if kind == "" {
		kind = document.DocumentKindDocument
	}

	doc := &document.Document{
		Path:             docPath,
		ProjectAlias:     docFile.Meta.Project,
		Title:            docFile.Meta.Title,
		Kind:             kind,
		ModificationTime: stat.ModTime().UnixNano(),
		Size:             stat.Size(),
		HasCode:          content.HasCode,
		HasImages:        content.HasImages,
		HasLinks:         content.HasLinks,
		CreatedAt:        docFile.Meta.Created.UTC().Format(document.TimestampLayout),
		UpdatedAt:        docFile.Meta.Updated.UTC().Format(document.TimestampLayout),
	}

	// Resolve existence against ALL rows, including soft-deleted ones: an
	// archived document keeps its .json on disk, so its row must be updated, not
	// re-inserted. The file's meta.archived is the archive state; the row follows.
	existing, err := idx.docStore.GetByPathIncludingDeletedTx(ctx, tx, docPath)
	archivedInDB := false
	switch {
	case err == nil:
		archivedInDB = existing.DeletedAt != ""
		if _, err = idx.docStore.UpdateTx(ctx, tx, doc); err != nil {
			return fmt.Errorf("updating doc table: %w", err)
		}
	case errors.Is(err, sql.ErrNoRows):
		if _, err = idx.docStore.CreateTx(ctx, tx, doc); err != nil {
			return fmt.Errorf("creating doc table entry: %w", err)
		}
	default:
		return fmt.Errorf("checking existing doc: %w", err)
	}

	switch {
	case docFile.Meta.Archived && !archivedInDB:
		if err := idx.docStore.SoftDeleteTx(ctx, tx, docPath); err != nil {
			return fmt.Errorf("archiving doc: %w", err)
		}
	case !docFile.Meta.Archived && archivedInDB:
		if err := idx.docStore.RestoreTx(ctx, tx, docPath); err != nil {
			return fmt.Errorf("restoring doc: %w", err)
		}
	}

	if docFile.Meta.Archived {
		if err := idx.ftsStore.DeleteDocumentTx(ctx, tx, docPath); err != nil && !strings.Contains(err.Error(), "not found") {
			return fmt.Errorf("removing archived doc from fts_doc: %w", err)
		}
	} else {
		headingsText := strings.Join(content.Headings, " ")
		bodyText := strings.Join(content.Body, " ")
		codeText := strings.Join(content.Code, " ")

		err = idx.ftsStore.UpdateDocumentTx(ctx, tx, docPath, content.Title, headingsText, bodyText, codeText)
		if err != nil {
			return fmt.Errorf("updating fts_doc: %w", err)
		}
	}

	err = idx.tagStore.RemoveAllDocumentTagsTx(ctx, tx, docPath)
	if err != nil {
		return fmt.Errorf("removing existing tags: %w", err)
	}

	if len(docFile.Meta.Tags) > 0 {
		err = idx.tagStore.AddTagsToDocumentTx(ctx, tx, docPath, docFile.Meta.Tags)
		if err != nil {
			return fmt.Errorf("adding document tags: %w", err)
		}
	}

	err = idx.linkStore.RemoveAllDocumentLinksTx(ctx, tx, docPath)
	if err != nil {
		return fmt.Errorf("removing existing links: %w", err)
	}

	if len(content.Links) > 0 {
		links := make([]*link.Link, 0, len(content.Links))
		for _, docLink := range content.Links {
			l, err := link.New(docLink.URL)
			if err != nil {
				continue
			}
			links = append(links, l)
		}

		if len(links) > 0 {
			err = idx.linkStore.AddLinksTx(ctx, tx, docPath, links)
			if err != nil {
				return fmt.Errorf("adding document links: %w", err)
			}
		}
	}

	// Reset asset links for this document, then re-add from parsed content
	if err := idx.assetStore.UnlinkAllFromDocumentTx(ctx, tx, docPath); err != nil {
		return fmt.Errorf("unlinking document assets: %w", err)
	}
	if len(content.Assets) > 0 {
		for _, as := range content.Assets {
			url := as.Path
			// Refs come as /assets/{projectAlias}/{hash}{ext} or wails://assets/...
			// (both contain "/assets/"). Parse from that segment with the canonical
			// asset.ParseAssetRef so the hash is the fixed 64-char prefix and
			// extension-less refs are handled the same way everywhere.
			i := strings.Index(url, "/assets/")
			if i == -1 {
				continue
			}
			hash, ext, err := asset.ParseAssetRef(url[i:])
			if err != nil {
				continue
			}

			_, checkErr := idx.assetStore.GetByHashTx(ctx, tx, hash)
			if checkErr != nil && !errors.Is(checkErr, asset.ErrNotFound) {
				return fmt.Errorf("looking up asset %s: %w", hash, checkErr)
			}
			if checkErr != nil {
				// No row (DB rebuilt, or upload not committed yet): rebuild it from the
				// vault file. A ref with no file stays unlinked; the next save's
				// re-index plus the orphan grace period cover an in-flight upload.
				if ext == "" {
					continue
				}
				fi, statErr := os.Stat(filepath.Join(idx.vault.AssetsPath(doc.ProjectAlias), hash+ext))
				if os.IsNotExist(statErr) {
					continue
				}
				if statErr != nil {
					return fmt.Errorf("stating asset %s%s: %w", hash, ext, statErr)
				}
				if !fi.Mode().IsRegular() || fi.Size() == 0 {
					continue
				}
				if _, err := idx.assetStore.UpsertTx(ctx, tx, &asset.Asset{
					Hash:      hash,
					Ext:       ext,
					Bytes:     fi.Size(),
					MIME:      asset.DetectMIME(ext),
					CreatedAt: time.Now(),
				}); err != nil {
					return fmt.Errorf("rebuilding asset row %s: %w", hash, err)
				}
			}

			if err := idx.assetStore.LinkToDocumentTx(ctx, tx, hash, docPath); err != nil {
				// Asset linking is not critical for document save; the next save re-links.
				logger.WithError(err).WithFields(map[string]any{
					"hash":    hash,
					"docPath": docPath,
				}).Warn("failed to link asset to document, continuing")
				continue
			}
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	idx.syncManager.NotifyChange(fmt.Sprintf("indexed %s", docPath))

	return nil
}

func (idx *Indexer) ReindexDocument(ctx context.Context, docPath string) error {
	return idx.IndexDocument(ctx, docPath)
}

func (idx *Indexer) RemoveDocument(ctx context.Context, docPath string) error {
	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	err = idx.ftsStore.DeleteDocumentTx(ctx, tx, docPath)
	if err != nil && !strings.Contains(err.Error(), "not found") {
		return fmt.Errorf("removing from fts_doc: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	idx.syncManager.NotifyChange(fmt.Sprintf("removed %s", docPath))

	return nil
}

func (idx *Indexer) RemoveDocumentCompletely(ctx context.Context, docPath string) error {
	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	err = idx.ftsStore.DeleteDocumentTx(ctx, tx, docPath)
	if err != nil && !strings.Contains(err.Error(), "not found") {
		return fmt.Errorf("removing from fts_doc: %w", err)
	}

	err = idx.docStore.HardDeleteTx(ctx, tx, docPath)
	if err != nil && !strings.Contains(err.Error(), "not found") {
		return fmt.Errorf("removing from doc table: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	idx.syncManager.NotifyChange(fmt.Sprintf("removed %s completely", docPath))

	return nil
}

func (idx *Indexer) ClearIndex(ctx context.Context) error {
	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	err = idx.ftsStore.DeleteAllTx(ctx, tx)
	if err != nil {
		return fmt.Errorf("clearing fts_doc: %w", err)
	}

	err = idx.ftsStore.DeleteAllJournalEntriesTx(ctx, tx)
	if err != nil {
		return fmt.Errorf("clearing fts_journal: %w", err)
	}

	// Doc rows survive so archive state is kept; zeroing the scan skip key makes
	// the next ScanAndIndexVault re-index every file into the cleared FTS.
	if _, err := tx.ExecContext(ctx, "UPDATE doc SET mtime_ns = 0"); err != nil {
		return fmt.Errorf("resetting doc scan keys: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}

// IndexAllJournals indexes all existing journal entries into fts_journal.
func (idx *Indexer) IndexAllJournals(ctx context.Context) error {
	// Clear existing journal FTS entries first
	if err := idx.ftsStore.DeleteAllJournalEntries(ctx); err != nil {
		return fmt.Errorf("clearing fts_journal: %w", err)
	}

	projectsPath := filepath.Join(idx.vault.RootPath(), "projects")

	entries, err := os.ReadDir(projectsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading projects directory: %w", err)
	}

	var filesIndexed int
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "@") {
			continue
		}

		projectAlias := entry.Name()
		journalDir := filepath.Join(projectsPath, projectAlias, "journal")

		journalFiles, err := os.ReadDir(journalDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			logger.Warnf("failed to read journal directory for %s: %v", projectAlias, err)
			continue
		}

		for _, journalFile := range journalFiles {
			if journalFile.IsDir() || !strings.HasSuffix(journalFile.Name(), ".json") {
				continue
			}

			// Extract date from filename (e.g., "2026-01-30.json" -> "2026-01-30")
			date := strings.TrimSuffix(journalFile.Name(), ".json")
			if journal.ValidateDate(date) != nil {
				continue
			}

			if err := idx.reindexJournalDate(ctx, projectAlias, date); err != nil {
				logger.Warnf("failed to index journal %s/%s: %v", projectAlias, date, err)
				continue
			}
			filesIndexed++
		}
	}

	logger.WithField("filesIndexed", filesIndexed).Info("indexed journal files")
	return nil
}

type PathChange struct {
	Status  string
	Path    string
	OldPath string
}

func (idx *Indexer) ReindexPaths(ctx context.Context, changes []PathChange) ([]string, error) {
	var corruptPaths []string
	var journalDates map[string]map[string]bool

	for _, change := range changes {
		p := change.Path
		if !strings.HasPrefix(p, "projects/") || !strings.HasSuffix(p, ".json") {
			continue
		}

		if isJournalPath(p) {
			if journalDates == nil {
				journalDates = make(map[string]map[string]bool)
			}
			addJournalDate := func(alias, date string) {
				if alias == "" || date == "" {
					return
				}
				if journalDates[alias] == nil {
					journalDates[alias] = make(map[string]bool)
				}
				journalDates[alias][date] = true
			}
			alias, date := parseJournalPath(p)
			addJournalDate(alias, date)
			// On rename/copy also reindex the old date so its stale entries are
			// cleared instead of orphaned in fts_journal.
			if change.OldPath != "" && isJournalPath(change.OldPath) {
				oldAlias, oldDate := parseJournalPath(change.OldPath)
				addJournalDate(oldAlias, oldDate)
			}
			continue
		}

		if !document.IsDocumentFileName(path.Base(p)) {
			continue
		}

		switch change.Status {
		case "D":
			if err := idx.RemoveDocumentCompletely(ctx, p); err != nil {
				logger.Warnf("failed to remove deleted document %s: %v", p, err)
			}
		case "A", "M":
			if err := idx.IndexDocument(ctx, p); err != nil {
				if errors.Is(err, document.ErrCorrupted) {
					logger.Warnf("skipping corrupt document %s: %v", p, err)
					corruptPaths = append(corruptPaths, p)
					continue
				}
				return corruptPaths, fmt.Errorf("indexing document %s: %w", p, err)
			}
		case "R", "C":
			if change.OldPath != "" {
				if err := idx.RemoveDocumentCompletely(ctx, change.OldPath); err != nil {
					logger.Warnf("failed to remove old path %s during rename: %v", change.OldPath, err)
				}
			}
			if err := idx.IndexDocument(ctx, p); err != nil {
				if errors.Is(err, document.ErrCorrupted) {
					logger.Warnf("skipping corrupt document %s: %v", p, err)
					corruptPaths = append(corruptPaths, p)
					continue
				}
				return corruptPaths, fmt.Errorf("indexing document %s: %w", p, err)
			}
		}
	}

	for alias, dates := range journalDates {
		for date := range dates {
			if err := idx.reindexJournalDate(ctx, alias, date); err != nil {
				logger.Warnf("failed to reindex journal %s/%s: %v", alias, date, err)
			}
		}
	}

	return corruptPaths, nil
}

func isJournalPath(p string) bool {
	parts := strings.Split(p, "/")
	return len(parts) >= 4 && parts[2] == "journal"
}

func parseJournalPath(p string) (alias, date string) {
	parts := strings.Split(p, "/")
	if len(parts) < 4 || parts[2] != "journal" {
		return "", ""
	}
	alias = parts[1]
	date = strings.TrimSuffix(parts[3], ".json")
	return alias, date
}

// ReindexAfterSyncPull re-indexes the vault after a sync pull brought in remote
// changes, then notifies the frontend to rebuild its search index. When headBefore
// and headAfter are both available, it performs a diff-scoped reindex (only the
// changed paths). Otherwise it falls back to a full ScanAndIndexVault. Failures
// are logged but never surfaced: search freshness is best-effort and must not
// fail an otherwise-successful sync.
func (idx *Indexer) ReindexAfterSyncPull(ctx context.Context, headBefore, headAfter string) {
	if headBefore != "" && headAfter != "" && headBefore != headAfter {
		entries, err := git.NewService().GetDiffNameStatus(ctx, config.GetDataDirectory(), headBefore, headAfter)
		if err != nil {
			logger.WithError(err).Warn("diff-scoped reindex failed, falling back to full scan")
		} else {
			changes := make([]PathChange, 0, len(entries))
			for _, e := range entries {
				p := strings.TrimPrefix(e.Path, "vault/")
				oldP := strings.TrimPrefix(e.OldPath, "vault/")
				changes = append(changes, PathChange{Status: e.Status, Path: p, OldPath: oldP})
			}
			corruptPaths, reindexErr := idx.ReindexPaths(ctx, changes)
			if reindexErr != nil {
				logger.WithError(reindexErr).Warn("diff-scoped reindex failed, falling back to full scan")
			} else {
				if len(corruptPaths) > 0 {
					logger.Warnf("%d corrupt vault file(s) skipped during sync reindex: %v", len(corruptPaths), corruptPaths)
				}
				logger.WithField("changedPaths", len(changes)).Info("diff-scoped reindex after sync pull completed")
				if idx.eventBus != nil {
					idx.eventBus.Emit(events.VaultReindexed, map[string]any{"reason": "sync-pull"})
				}
				return
			}
		}
	}

	logger.Info("reindexing vault after sync pull (full scan)")
	if _, err := idx.ScanAndIndexVault(ctx); err != nil {
		logger.WithError(err).Warn("reindex after sync pull failed")
		return
	}
	if idx.eventBus != nil {
		idx.eventBus.Emit(events.VaultReindexed, map[string]any{"reason": "sync-pull"})
	}
}

func (idx *Indexer) reindexJournalDate(ctx context.Context, projectAlias, date string) error {
	journalDir := filepath.Join(idx.vault.RootPath(), "projects", projectAlias, "journal")
	journalFile := filepath.Join(journalDir, date+".json")

	// Clear, read and reinsert in one transaction: a mid-way failure can't leave
	// the date partially indexed, and the write lock taken by the delete makes a
	// concurrent journal append's FTS write land after this commit.
	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if err := idx.ftsStore.DeleteJournalEntriesByDateTx(ctx, tx, projectAlias, date); err != nil {
		return fmt.Errorf("clearing journal entries for %s/%s: %w", projectAlias, date, err)
	}

	data, err := os.ReadFile(journalFile)
	if err != nil {
		if os.IsNotExist(err) {
			return tx.Commit()
		}
		return fmt.Errorf("reading journal file: %w", err)
	}

	var file journal.JournalFile
	if err := json.Unmarshal(data, &file); err != nil {
		logger.Warnf("failed to parse journal file %s: %v", journalFile, err)
		return nil
	}

	for _, entry := range file.Entries {
		if entry.Deleted {
			continue
		}
		if err := idx.ftsStore.InsertJournalEntryTx(ctx, tx, projectAlias, date, entry.ID, entry.Content, entry.Tags); err != nil {
			logger.Warnf("failed to index journal entry %s/%s/%s: %v", projectAlias, date, entry.ID, err)
		}
	}
	return tx.Commit()
}
