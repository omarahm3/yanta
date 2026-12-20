package system

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
	"yanta/internal/asset"
	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/indexer"
	"yanta/internal/link"
	"yanta/internal/migration"
	"yanta/internal/project"
	"yanta/internal/search"
	"yanta/internal/tag"
	"yanta/internal/testutil"
	"yanta/internal/vault"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_MigrateToGitDirectory_RefusesWhileGitBusy(t *testing.T) {
	s := NewService(nil, events.NewEventBus(), "", nil, git.NewOperationLock())
	release, _, ok := s.gitLock.TryAcquire("sync")
	require.True(t, ok)
	defer release()

	target := t.TempDir()
	err := s.MigrateToGitDirectory(context.Background(), target, migration.StrategyUseLocal)
	assert.ErrorContains(t, err, "GIT_OPERATION_IN_PROGRESS")

	entries, err := os.ReadDir(target)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestService_SaveCrashReport(t *testing.T) {
	s := NewService(nil, events.NewEventBus(), "", nil, git.NewOperationLock())
	dir := t.TempDir()

	tests := []struct {
		name    string
		path    string
		wantErr string
	}{
		{name: "empty path", path: "", wantErr: "no output path"},
		{name: "non-log extension", path: filepath.Join(dir, "report.txt"), wantErr: "only .log"},
		{name: "uppercase log extension", path: filepath.Join(dir, "REPORT.LOG")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.SaveCrashReport(context.Background(), tt.path, "crash body")
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				if tt.path != "" {
					assert.NoFileExists(t, tt.path)
				}
				return
			}
			require.NoError(t, err)
			content, err := os.ReadFile(tt.path)
			require.NoError(t, err)
			assert.Equal(t, "crash body", string(content))
		})
	}
}

func mustMarshalContent(content []document.BlockNoteContent) json.RawMessage {
	data, err := json.Marshal(content)
	if err != nil {
		panic(err)
	}
	return data
}

func createTestDoc(t *testing.T, v *vault.Vault, projectAlias, title string, tags []string) string {
	t.Helper()

	docFile := document.NewDocumentFile(projectAlias, title, tags)
	docFile.Blocks = []document.BlockNoteBlock{
		{
			ID:    "block-1",
			Type:  "heading",
			Props: map[string]any{"level": float64(1)},
			Content: mustMarshalContent([]document.BlockNoteContent{
				{Type: "text", Text: title},
			}),
		},
		{
			ID:   "block-2",
			Type: "paragraph",
			Content: mustMarshalContent([]document.BlockNoteContent{
				{Type: "text", Text: "Test content for " + title},
			}),
		},
	}

	writer := document.NewFileWriter(v)
	aliasSlug := strings.TrimPrefix(projectAlias, "@")
	filename := fmt.Sprintf("doc-%s-%d.json", aliasSlug, time.Now().UnixNano())
	relPath := filepath.Join("projects", projectAlias, filename)
	err := writer.WriteFile(relPath, docFile)
	require.NoError(t, err, "Failed to write test document")

	return filepath.ToSlash(relPath)
}

func TestService_ReindexDatabase(t *testing.T) {
	t.Run("successfully reindexes entire database", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		defer testutil.CleanupTestDB(t, db)

		tempDir := t.TempDir()
		v, err := vault.New(vault.Config{RootPath: tempDir})
		require.NoError(t, err)

		docStore := document.NewStore(db)
		projectStore := project.NewStore(db)
		ftsStore := search.NewStore(db)
		tagStore := tag.NewStore(db)
		linkStore := link.NewStore(db)
		assetStore := asset.NewStore(db)

		_, err = db.Exec("INSERT INTO project (id, alias, name) VALUES ('test-id', '@test-project', 'Test')")
		require.NoError(t, err)

		createTestDoc(t, v, "@test-project", "Doc One", []string{"tag1"})
		createTestDoc(t, v, "@test-project", "Doc Two", []string{"tag2"})

		idx := indexer.New(db, v, docStore, projectStore, ftsStore, tagStore, linkStore, assetStore, git.NewMockSyncManager(), events.NewEventBus())

		service := NewService(db, events.NewEventBus(), "", idx, git.NewOperationLock())

		ctx := context.Background()
		err = service.ReindexDatabase(ctx)

		assert.NoError(t, err)

		var count int
		err = db.QueryRow("SELECT COUNT(*) FROM doc").Scan(&count)
		require.NoError(t, err)
		assert.Equal(t, 2, count, "should have 2 documents indexed")

		paths, err := ftsStore.Search(ctx, "Doc")
		require.NoError(t, err)
		assert.Equal(t, 2, len(paths), "both documents should be searchable")
	})

	t.Run("handles empty vault gracefully", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		defer testutil.CleanupTestDB(t, db)

		tempDir := t.TempDir()
		v, err := vault.New(vault.Config{RootPath: tempDir})
		require.NoError(t, err)

		docStore := document.NewStore(db)
		projectStore := project.NewStore(db)
		ftsStore := search.NewStore(db)
		tagStore := tag.NewStore(db)
		linkStore := link.NewStore(db)
		assetStore := asset.NewStore(db)

		idx := indexer.New(db, v, docStore, projectStore, ftsStore, tagStore, linkStore, assetStore, git.NewMockSyncManager(), events.NewEventBus())

		service := NewService(db, events.NewEventBus(), "", idx, git.NewOperationLock())

		err = service.ReindexDatabase(context.Background())
		assert.NoError(t, err)
	})

	t.Run("returns error when indexer is nil", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		defer testutil.CleanupTestDB(t, db)

		service := NewService(db, events.NewEventBus(), "", nil, git.NewOperationLock())

		err := service.ReindexDatabase(context.Background())
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "indexer not available")
	})

	t.Run("clears stale index entries before reindexing", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		defer testutil.CleanupTestDB(t, db)

		tempDir := t.TempDir()
		v, err := vault.New(vault.Config{RootPath: tempDir})
		require.NoError(t, err)

		docStore := document.NewStore(db)
		projectStore := project.NewStore(db)
		ftsStore := search.NewStore(db)
		tagStore := tag.NewStore(db)
		linkStore := link.NewStore(db)
		assetStore := asset.NewStore(db)

		_, err = db.Exec("INSERT INTO project (id, alias, name) VALUES ('test-id', '@test-project', 'Test')")
		require.NoError(t, err)

		docPath := createTestDoc(t, v, "@test-project", "Will Delete", []string{"tag1"})

		idx := indexer.New(db, v, docStore, projectStore, ftsStore, tagStore, linkStore, assetStore, git.NewMockSyncManager(), events.NewEventBus())

		ctx := context.Background()
		err = idx.IndexDocument(ctx, docPath)
		require.NoError(t, err)

		fullPath, _ := v.DocumentPath(docPath)
		err = os.Remove(fullPath)
		require.NoError(t, err)

		service := NewService(db, events.NewEventBus(), "", idx, git.NewOperationLock())
		err = service.ReindexDatabase(ctx)
		require.NoError(t, err)

		paths, err := ftsStore.Search(ctx, "Will Delete")
		require.NoError(t, err)
		assert.Equal(t, 0, len(paths), "deleted document should not be in index")

		var count int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM doc").Scan(&count))
		assert.Equal(t, 0, count, "row for a deleted file should be pruned")
	})

	t.Run("keeps asset links with an archived project on disk", func(t *testing.T) {
		db := testutil.SetupTestDB(t)
		defer testutil.CleanupTestDB(t, db)

		v, err := vault.New(vault.Config{RootPath: t.TempDir()})
		require.NoError(t, err)

		docStore := document.NewStore(db)
		projectStore := project.NewStore(db)
		ftsStore := search.NewStore(db)
		assetStore := asset.NewStore(db)
		assetService := asset.NewService(asset.ServiceConfig{DB: db, Store: assetStore, Vault: v, SyncManager: git.NewMockSyncManager()})
		idx := indexer.New(db, v, docStore, projectStore, ftsStore, tag.NewStore(db), link.NewStore(db), assetStore, git.NewMockSyncManager(), events.NewEventBus())

		_, err = db.Exec("INSERT INTO project (id, alias, name) VALUES ('test-id', '@test-project', 'Test')")
		require.NoError(t, err)
		_, err = db.Exec("INSERT INTO project (id, alias, name, deleted_at) VALUES ('arch-id', '@archived', 'Archived', '2026-01-01T00:00:00Z')")
		require.NoError(t, err)
		require.NoError(t, v.WriteProjectMetadata(&vault.ProjectMetadata{Alias: "@archived", Name: "Archived", CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}))

		data := []byte("manual reindex image")
		hash := asset.ComputeHash(data)
		require.NoError(t, os.MkdirAll(v.AssetsPath("@test-project"), 0755))
		assetPath := filepath.Join(v.AssetsPath("@test-project"), hash+".png")
		require.NoError(t, os.WriteFile(assetPath, data, 0644))
		_, err = assetStore.Upsert(context.Background(), &asset.Asset{Hash: hash, Ext: ".png", Bytes: int64(len(data)), MIME: "image/png", CreatedAt: time.Now().Add(-48 * time.Hour)})
		require.NoError(t, err)

		canvasPath := "projects/@test-project/doc-canvas-manual-reindex.json"
		require.NoError(t, document.NewFileWriter(v).WriteFile(canvasPath, &document.DocumentFile{
			Meta:   document.DocumentMeta{Project: "@test-project", Title: "Canvas", Created: time.Now(), Updated: time.Now()},
			Kind:   document.DocumentKindCanvas,
			Scene:  json.RawMessage(`{"elements":[],"appState":{}}`),
			Assets: map[string]string{"file1": fmt.Sprintf("/assets/@test-project/%s.png", hash)},
		}))

		ctx := context.Background()
		require.NoError(t, idx.IndexDocument(ctx, canvasPath))

		service := NewService(db, events.NewEventBus(), "", idx, git.NewOperationLock())
		require.NoError(t, service.ReindexDatabase(ctx))

		linked, err := assetStore.GetDocumentAssets(ctx, canvasPath)
		require.NoError(t, err)
		assert.Len(t, linked, 1)

		deleted, err := assetService.CleanupOrphans(ctx, "@test-project")
		require.NoError(t, err)
		assert.Equal(t, 0, deleted)
		_, err = os.Stat(assetPath)
		assert.NoError(t, err, "asset file must survive reindex + cleanup")
	})

}

func TestSanitizeFrontendLogData_BoundsDepthArraysAndRunes(t *testing.T) {
	nested := map[string]any{"a": map[string]any{"b": map[string]any{"c": map[string]any{"d": map[string]any{"e": 1}}}}}
	out := sanitizeFrontendLogData(nested, 0)
	a, ok := out["a"].(map[string]any)
	require.True(t, ok)
	b, ok := a["b"].(map[string]any)
	require.True(t, ok)
	c, ok := b["c"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "[depth-limited]", c["d"])

	arr := sanitizeFrontendLogData(map[string]any{"list": []any{1, "x", map[string]any{"k": "v"}}}, 0)["list"]
	items, ok := arr.([]any)
	require.True(t, ok, "[]any must be sanitized as a list, got %T", arr)
	assert.Len(t, items, 3)

	assert.True(t, utf8.ValidString(truncateMessage(strings.Repeat("é", 300), 401)))
}
