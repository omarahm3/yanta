package document

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"yanta/internal/events"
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

	service := NewService(database, docStore, v, idx, projectCache, events.NewEventBus())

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