package document

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/project"
	"yanta/internal/testutil"
	"yanta/internal/vault"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingIndexer struct {
	*mockIndexer
	failWith error
}

func (f *failingIndexer) IndexDocument(ctx context.Context, docPath string) error {
	if f.failWith != nil {
		return f.failWith
	}
	return f.mockIndexer.IndexDocument(ctx, docPath)
}

func (f *failingIndexer) IndexDocumentFile(ctx context.Context, docPath string, docFile *DocumentFile) error {
	if f.failWith != nil {
		return f.failWith
	}
	return f.mockIndexer.IndexDocumentFile(ctx, docPath, docFile)
}

func setupIndexFailureTest(t *testing.T) (*Service, *vault.Vault, *failingIndexer, func()) {
	database := testutil.SetupTestDB(t)

	tmpDir := t.TempDir()
	v, err := vault.New(vault.Config{RootPath: tmpDir})
	require.NoError(t, err)

	projectStore := project.NewStore(database)
	p, err := project.New("Test", "@test", "", "")
	require.NoError(t, err)
	p, err = projectStore.Create(context.Background(), p)
	require.NoError(t, err)

	docStore := NewStore(database)
	fm := NewFileManager(v)

	idx := &failingIndexer{
		mockIndexer: &mockIndexer{store: docStore, fm: fm},
	}

	projectCache := &mockProjectCache{
		projects: map[string]*project.Project{p.Alias: p},
	}

	service := NewService(database, docStore, v, idx, projectCache, events.NewEventBus(), nil, git.NewOperationLock())

	cleanup := func() {
		testutil.CleanupTestDB(t, database)
	}

	return service, v, idx, cleanup
}

func paragraphBlock(id, text string) BlockNoteBlock {
	return BlockNoteBlock{
		ID:      id,
		Type:    "paragraph",
		Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: text}}),
	}
}

func TestSave_UpdateIndexFailure_RestoresPreviousContent(t *testing.T) {
	service, v, idx, cleanup := setupIndexFailureTest(t)
	defer cleanup()

	path, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original",
		Blocks:       []BlockNoteBlock{paragraphBlock("b1", "original body")},
	})
	require.NoError(t, err)
	idx.failWith = errors.New("index boom")

	_, err = service.Save(context.Background(), SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated",
		Blocks:       []BlockNoteBlock{paragraphBlock("b2", "updated body")},
	})
	require.Error(t, err, "Save should surface the index failure")
	assert.Contains(t, err.Error(), "index boom")

	abs, err := v.DocumentPath(path)
	require.NoError(t, err)
	raw, err := os.ReadFile(abs)
	require.NoError(t, err, "document file must survive a failed update-save")

	var restored DocumentFile
	require.NoError(t, json.Unmarshal(raw, &restored))
	assert.Equal(t, "Original", restored.Meta.Title, "previous content must be restored intact")
}

func TestSave_CreateIndexFailure_RemovesFile(t *testing.T) {
	service, v, idx, cleanup := setupIndexFailureTest(t)
	defer cleanup()

	_, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Baseline",
		Blocks:       []BlockNoteBlock{paragraphBlock("b0", "body")},
	})
	require.NoError(t, err)

	projDir := filepath.Join(v.RootPath(), "projects", "@test")
	before, err := os.ReadDir(projDir)
	require.NoError(t, err)

	idx.failWith = errors.New("index boom")
	_, err = service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Never Indexed",
		Blocks:       []BlockNoteBlock{paragraphBlock("b1", "body")},
	})
	require.Error(t, err)

	after, err := os.ReadDir(projDir)
	require.NoError(t, err)
	assert.Len(t, after, len(before), "unindexed new document file must be removed")
}
func TestSave_UpdateIndexFailure_NotesRestoredHash(t *testing.T) {
	service, _, idx, cleanup := setupIndexFailureTest(t)
	defer cleanup()
	ctx := context.Background()

	w := &recordingWatcher{hashes: map[string]string{}}
	service.watcher = w

	path, err := service.Save(ctx, SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original",
		Blocks:       []BlockNoteBlock{paragraphBlock("b1", "original body")},
	})
	require.NoError(t, err)

	idx.failWith = errors.New("index boom")
	_, err = service.Save(ctx, SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated",
		Blocks:       []BlockNoteBlock{paragraphBlock("b2", "updated body")},
	})
	require.Error(t, err)

	restoredHash, err := service.GetDocumentHash(ctx, path)
	require.NoError(t, err)
	assert.Equal(t, restoredHash, w.hashes[path], "watcher must be told the restored content hash")
}

func TestSave_NotedHashMatchesDiskHash(t *testing.T) {
	service, _, _, cleanup := setupIndexFailureTest(t)
	defer cleanup()
	ctx := context.Background()

	w := &recordingWatcher{hashes: map[string]string{}}
	service.watcher = w

	path, err := service.Save(ctx, SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original",
		Tags:         []string{"Alpha", "beta"},
		Blocks:       []BlockNoteBlock{paragraphBlock("b1", "original body")},
	})
	require.NoError(t, err)

	_, err = service.Save(ctx, SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated",
		Blocks:       []BlockNoteBlock{paragraphBlock("b2", "updated body")},
	})
	require.NoError(t, err)

	diskHash, err := service.GetDocumentHash(ctx, path)
	require.NoError(t, err)
	assert.Equal(t, diskHash, w.hashes[path])
}
