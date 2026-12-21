package document

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yanta/internal/asset"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/logger"
	"yanta/internal/project"
	"yanta/internal/testutil"
	"yanta/internal/vault"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain ensures logger cleanup after all tests complete
// This prevents file handle leaks that cause test hangs
func TestMain(m *testing.M) {
	// Run all tests
	code := m.Run()

	// Close logger file handle to prevent hang
	// Must be called before os.Exit() as defer doesn't work with os.Exit()
	logger.Close()

	os.Exit(code)
}

type mockIndexer struct {
	indexedPaths   []string
	reindexedPaths []string
	removedPaths   []string
	store          *Store
	fm             *FileManager
}

type mockProjectCache struct {
	projects map[string]*project.Project
}

func (m *mockProjectCache) GetByAlias(ctx context.Context, alias string) (*project.Project, error) {
	if p, ok := m.projects[alias]; ok {
		return p, nil
	}
	return nil, assert.AnError
}

func (m *mockIndexer) IndexDocument(ctx context.Context, docPath string) error {
	file, err := m.fm.ReadFile(docPath)
	if err != nil {
		return err
	}
	return m.IndexDocumentFile(ctx, docPath, file)
}

func (m *mockIndexer) IndexDocumentFile(ctx context.Context, docPath string, file *DocumentFile) error {
	m.indexedPaths = append(m.indexedPaths, docPath)

	created := file.Meta.Created.UTC().Format(TimestampLayout)
	updated := file.Meta.Updated.UTC().Format(TimestampLayout)

	existing, err := m.store.GetByPath(ctx, docPath)
	if err != nil {
		doc := New(docPath, file.Meta.Project, file.Meta.Title, WithTimestamps(created, updated, ""))
		_, err = m.store.Create(ctx, doc)
		return err
	}

	existing.Title = file.Meta.Title
	existing.ProjectAlias = file.Meta.Project
	existing.CreatedAt = created
	existing.UpdatedAt = updated
	_, err = m.store.Update(ctx, existing)
	return err
}

func (m *mockIndexer) ReindexDocument(ctx context.Context, docPath string) error {
	m.reindexedPaths = append(m.reindexedPaths, docPath)

	file, err := m.fm.ReadFile(docPath)
	if err != nil {
		return err
	}

	existingDoc, err := m.store.GetByPath(ctx, docPath)
	if err != nil {
		return err
	}

	existingDoc.Title = file.Meta.Title
	_, err = m.store.Update(ctx, existingDoc)
	return err
}

func (m *mockIndexer) RemoveDocument(ctx context.Context, docPath string) error {
	m.removedPaths = append(m.removedPaths, docPath)
	return m.store.SoftDelete(ctx, docPath)
}

func setupServiceTest(t *testing.T) (*Service, *vault.Vault, func()) {
	database := testutil.SetupTestDB(t)

	tmpDir := t.TempDir()
	v, err := vault.New(vault.Config{RootPath: tmpDir})
	require.NoError(t, err, "failed to create vault")

	projectStore := project.NewStore(database)
	p, err := project.New("Test", "@test", "", "")
	require.NoError(t, err, "failed to create project")
	p, err = projectStore.Create(context.Background(), p)
	require.NoError(t, err, "failed to save test project")

	docStore := NewStore(database)
	fm := NewFileManager(v)

	idx := &mockIndexer{
		store: docStore,
		fm:    fm,
	}

	projectCache := &mockProjectCache{
		projects: map[string]*project.Project{
			p.Alias: p,
		},
	}

	service := NewService(database, docStore, v, idx, projectCache, events.NewEventBus(), nil, git.NewOperationLock())

	cleanup := func() {
		// Close logger to prevent file handle leak
		logger.Close()
		testutil.CleanupTestDB(t, database)
	}

	return service, v, cleanup
}

func TestService_Save_Create(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Test Document",
		Blocks: []BlockNoteBlock{
			{
				ID:   "block1",
				Type: "paragraph",
				Content: mustMarshalContent([]BlockNoteContent{
					{Type: "text", Text: "Hello World"},
				}),
			},
		},
		Tags: []string{"test", "sample"},
	}

	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() failed")
	require.NotEmpty(t, path, "Expected non-empty path")

	assert.Contains(t, path, "projects/@test/doc-")
	assert.Contains(t, path, ".json")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Test Document", doc.Title)
	assert.Equal(t, "@test", doc.ProjectAlias)
	assert.Len(t, doc.Tags, 2)
}

func TestService_Save_RecreateDeletedDocument(t *testing.T) {
	service, v, cleanup := setupServiceTest(t)
	defer cleanup()
	ctx := context.Background()

	docPath, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: "Original"})
	require.NoError(t, err)

	_, err = service.Save(ctx, SaveRequest{Path: docPath, ProjectAlias: "@test", Title: "Recreated", Recreate: true})
	require.Error(t, err, "recreate must refuse to overwrite an existing file")

	absPath, err := v.DocumentPath(docPath)
	require.NoError(t, err)
	require.NoError(t, os.Remove(absPath))

	_, err = service.Save(ctx, SaveRequest{Path: "projects/@other/doc-other-abc.json", ProjectAlias: "@test", Title: "Elsewhere", Recreate: true})
	require.Error(t, err, "recreate must stay inside the request's project")

	gotPath, err := service.Save(ctx, SaveRequest{Path: docPath, ProjectAlias: "@test", Title: "Recreated", Recreate: true})
	require.NoError(t, err)
	assert.Equal(t, docPath, gotPath)

	file, err := NewFileReader(v).ReadFile(docPath)
	require.NoError(t, err)
	assert.Equal(t, "Recreated", file.Meta.Title)

	doc, err := service.Get(ctx, docPath)
	require.NoError(t, err)
	assert.Equal(t, "Recreated", doc.Title)
}

func TestService_Save_NilBlocks(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Document With Nil Blocks",
		Blocks:       nil,
		Tags:         []string{},
	}

	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() should succeed with nil blocks")
	require.NotEmpty(t, path, "Expected non-empty path")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Document With Nil Blocks", doc.Title)
	require.NotNil(t, doc.File, "File should not be nil")
	require.NotNil(t, doc.File.Blocks, "Blocks should be normalized to empty slice, not nil")
	assert.Len(t, doc.File.Blocks, 0, "Blocks should be empty")
}

func TestService_Save_Canvas(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	scene := json.RawMessage(`{"elements":[{"id":"rect1","type":"rectangle","x":100,"y":100}],"appState":{}}`)

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Test Canvas",
		Kind:         DocumentKindCanvas,
		Scene:        scene,
		Tags:         []string{"diagram"},
	}

	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() failed for canvas")
	require.NotEmpty(t, path, "Expected non-empty path")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Test Canvas", doc.Title)
	assert.Equal(t, "@test", doc.ProjectAlias)
	assert.Len(t, doc.Tags, 1)

	require.NotNil(t, doc.File, "File should not be nil")
	assert.Equal(t, DocumentKindCanvas, doc.File.Kind)
	assert.NotNil(t, doc.File.Scene, "Scene should not be nil")
	assert.Nil(t, doc.File.Blocks, "Blocks should be nil for canvas")
}

func TestService_Save_Canvas_Update(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	scene := json.RawMessage(`{"elements":[],"appState":{}}`)

	createReq := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original Canvas",
		Kind:         DocumentKindCanvas,
		Scene:        scene,
		Tags:         []string{"diagram"},
	}

	path, err := service.Save(context.Background(), createReq)
	require.NoError(t, err, "Create canvas failed")

	updatedScene := json.RawMessage(`{"elements":[{"id":"text1","type":"text","x":50,"y":50,"text":"Hello"}],"appState":{}}`)
	updateReq := SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated Canvas",
		Kind:         DocumentKindCanvas,
		Scene:        updatedScene,
		Tags:         []string{"diagram", "updated"},
	}

	updatedPath, err := service.Save(context.Background(), updateReq)
	require.NoError(t, err, "Update canvas failed")
	assert.Equal(t, path, updatedPath, "Path should remain the same")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Updated Canvas", doc.Title)
	assert.Equal(t, DocumentKindCanvas, doc.File.Kind)
}

func TestService_Save_Canvas_PersistsAssets(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	hash := "a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9b94d27b9934d3e08"
	ref := "/assets/@test/" + hash + ".png"
	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Canvas With Image",
		Kind:         DocumentKindCanvas,
		Scene:        json.RawMessage(`{"elements":[{"id":"img1","type":"image","fileId":"file1"}],"appState":{}}`),
		Assets:       map[string]string{"file1": ref},
	}

	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() failed")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	require.NotNil(t, doc.File)
	// Without this, canvas images are never linked in doc_asset and get reaped by
	// orphan cleanup.
	assert.Equal(t, ref, doc.File.Assets["file1"], "canvas asset ref should persist")
}

func TestService_Save_PreservesAliases(t *testing.T) {
	service, v, cleanup := setupServiceTest(t)
	defer cleanup()

	path, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Has Aliases",
		Blocks:       []BlockNoteBlock{},
		Tags:         []string{},
	})
	require.NoError(t, err)

	// Aliases aren't part of SaveRequest; inject them onto the persisted file to
	// simulate a doc that already carries aliases.
	fm := NewFileManager(v)
	file, err := fm.ReadFile(path)
	require.NoError(t, err)
	file.Meta.Aliases = []string{"nickname"}
	require.NoError(t, fm.WriteFile(path, file))

	_, err = service.Save(context.Background(), SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Has Aliases Updated",
		Blocks:       []BlockNoteBlock{},
		Tags:         []string{},
	})
	require.NoError(t, err)

	after, err := fm.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"nickname"}, after.Meta.Aliases, "aliases must survive a save")
}

func TestService_Save_RejectsKindFlip(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	path, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "A Canvas",
		Kind:         DocumentKindCanvas,
		Scene:        json.RawMessage(`{"elements":[],"appState":{}}`),
		Tags:         []string{},
	})
	require.NoError(t, err)

	_, err = service.Save(context.Background(), SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Now A Document",
		Kind:         DocumentKindDocument,
		Blocks:       []BlockNoteBlock{},
		Tags:         []string{},
	})
	require.Error(t, err, "flipping canvas -> document must be rejected")
	assert.Contains(t, err.Error(), "cannot change document kind")
}

func TestService_Save_Update(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	createReq := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Original"}})},
		},
		Tags: []string{"original"},
	}

	path, err := service.Save(context.Background(), createReq)
	require.NoError(t, err, "Create failed")

	updateReq := SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Updated"}})},
		},
		Tags: []string{"updated"},
	}

	updatedPath, err := service.Save(context.Background(), updateReq)
	require.NoError(t, err, "Update failed")
	assert.Equal(t, path, updatedPath, "Path should remain the same")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Updated Title", doc.Title)
	assert.Contains(t, doc.Tags, "updated")
}

func TestService_Save_RejectsProjectMismatch(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	path, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original Title",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err, "Create failed")

	_, err = service.Save(context.Background(), SaveRequest{
		Path:         path,
		ProjectAlias: "@other",
		Title:        "Restamped Title",
		Blocks:       []BlockNoteBlock{},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match document project")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err)
	assert.Equal(t, "Original Title", doc.Title)
	assert.Equal(t, "@test", doc.ProjectAlias)

	file, err := service.fm.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "@test", file.Meta.Project)
	assert.Equal(t, "Original Title", file.Meta.Title)
}

func TestService_Save_EmptyProjectAlias(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "",
		Title:        "Test",
		Blocks:       []BlockNoteBlock{},
	}

	_, err := service.Save(context.Background(), req)
	assert.Error(t, err, "Expected error for empty project_alias")
	assert.Contains(t, err.Error(), "invalid project_alias")
}

func TestService_Save_EmptyTitle(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "",
		Blocks:       []BlockNoteBlock{},
	}

	_, err := service.Save(context.Background(), req)
	assert.Error(t, err, "Expected error for empty title")
	assert.Contains(t, err.Error(), "title is required")
}

func TestService_Save_ExpectedHash_Conflict(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	// Create a document
	createReq := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Original"}})},
		},
		Tags: []string{"original"},
	}

	path, err := service.Save(context.Background(), createReq)
	require.NoError(t, err, "Create failed")

	// Get the current hash
	hash, err := service.GetDocumentHash(context.Background(), path)
	require.NoError(t, err, "GetDocumentHash failed")

	// Simulate external modification by saving with different content
	externalReq := SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Externally Modified",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "External change"}})},
		},
		Tags: []string{"external"},
	}
	_, err = service.Save(context.Background(), externalReq)
	require.NoError(t, err, "External save failed")

	// Try to save with the old hash - should fail with conflict
	updateReq := SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Updated"}})},
		},
		Tags:         []string{"updated"},
		ExpectedHash: hash,
	}

	_, err = service.Save(context.Background(), updateReq)
	assert.ErrorIs(t, err, ErrConflict, "Expected ErrConflict for hash mismatch")
}

func TestService_Save_ExpectedHash_Match(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	// Create a document
	createReq := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Original Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Original"}})},
		},
		Tags: []string{"original"},
	}

	path, err := service.Save(context.Background(), createReq)
	require.NoError(t, err, "Create failed")

	// Get the current hash
	hash, err := service.GetDocumentHash(context.Background(), path)
	require.NoError(t, err, "GetDocumentHash failed")

	// Save with the correct hash - should succeed
	updateReq := SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Updated Title",
		Blocks: []BlockNoteBlock{
			{ID: "block1", Type: "paragraph", Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Updated"}})},
		},
		Tags:         []string{"updated"},
		ExpectedHash: hash,
	}

	updatedPath, err := service.Save(context.Background(), updateReq)
	require.NoError(t, err, "Save with correct hash should succeed")
	assert.Equal(t, path, updatedPath, "Path should remain the same")

	// Verify the update was applied
	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Updated Title", doc.Title)
}

func TestService_Get(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Get Test",
		Blocks: []BlockNoteBlock{
			{
				ID:   "block1",
				Type: "heading",
				Props: map[string]any{
					"level": 1,
				},
				Content: mustMarshalContent([]BlockNoteContent{
					{Type: "text", Text: "Heading"},
				}),
			},
		},
		Tags: []string{"test"},
	}

	path, _ := service.Save(context.Background(), req)

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() failed")
	assert.Equal(t, "Get Test", doc.Title)
	assert.Equal(t, "@test", doc.ProjectAlias)
	assert.NotNil(t, doc.File)
	assert.Len(t, doc.File.Blocks, 1)
	assert.Equal(t, "heading", doc.File.Blocks[0].Type)
}

func TestService_Preview(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Preview Test",
		Blocks: []BlockNoteBlock{
			{
				ID:      "h1",
				Type:    "heading",
				Props:   map[string]any{"level": 1},
				Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "Architecture"}}),
			},
			{
				ID:      "p1",
				Type:    "paragraph",
				Content: mustMarshalContent([]BlockNoteContent{{Type: "text", Text: "The auth middleware validates tokens."}}),
			},
		},
		Tags: []string{"security"},
	}
	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() failed")

	blocksJSON, err := service.Preview(context.Background(), path)
	require.NoError(t, err, "Preview() failed")

	// Returns the document's blocks as JSON (the finder renders them read-only).
	assert.Contains(t, blocksJSON, `"type":"heading"`)
	assert.Contains(t, blocksJSON, "Architecture")
	assert.Contains(t, blocksJSON, "The auth middleware validates tokens.")
}

func TestService_Preview_EmptyPath(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	_, err := service.Preview(context.Background(), "   ")
	assert.Error(t, err, "Expected error for empty path")
}

func TestService_Preview_NotFound(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	_, err := service.Preview(context.Background(), "projects/@test/doc-does-not-exist.json")
	assert.Error(t, err, "Expected error for missing document")
}

func TestService_Get_IncludesArchived(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Archived Doc",
		Blocks:       []BlockNoteBlock{},
	}

	path, _ := service.Save(context.Background(), req)
	err := service.SoftDelete(context.Background(), path)
	require.NoError(t, err, "SoftDelete() failed")

	doc, err := service.Get(context.Background(), path)
	require.NoError(t, err, "Get() should return archived documents")
	assert.Equal(t, path, doc.Path)
	assert.NotEmpty(t, doc.DeletedAt, "archived document should expose deleted timestamp")
}

func TestService_Get_EmptyPath(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	_, err := service.Get(context.Background(), "")
	assert.Error(t, err, "Expected error for empty path")
	assert.Contains(t, err.Error(), "path is required")
}

func TestService_ListByProject(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	for i := 1; i <= 3; i++ {
		req := SaveRequest{
			ProjectAlias: "@test",
			Title:        "Document " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
			Tags:         []string{},
		}
		_, err := service.Save(context.Background(), req)
		require.NoError(t, err, "Failed to create document %d", i)
	}

	docs, err := service.ListByProject(context.Background(), "@test", false, 10, 0)
	require.NoError(t, err, "ListByProject() failed")
	assert.Len(t, docs, 3, "Expected 3 documents")
}

func TestService_ListRecent_AcrossProjects(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	for _, alias := range []string{"@test", "@other"} {
		_, err := service.Save(context.Background(), SaveRequest{
			ProjectAlias: alias,
			Title:        "Doc in " + alias,
			Blocks:       []BlockNoteBlock{},
			Tags:         []string{},
		})
		require.NoError(t, err)
	}

	docs, err := service.ListRecent(context.Background(), 10)
	require.NoError(t, err, "ListRecent() failed")
	assert.Len(t, docs, 2, "ListRecent should return documents across all projects")

	aliases := map[string]bool{}
	for _, d := range docs {
		aliases[d.ProjectAlias] = true
	}
	assert.True(t, aliases["@test"] && aliases["@other"], "ListRecent should span multiple projects")
}

func TestService_ListRecent_Limit(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	for i := 1; i <= 5; i++ {
		_, err := service.Save(context.Background(), SaveRequest{
			ProjectAlias: "@test",
			Title:        "Document " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
		})
		require.NoError(t, err)
	}

	docs, err := service.ListRecent(context.Background(), 3)
	require.NoError(t, err)
	assert.Len(t, docs, 3, "ListRecent should honor the limit")
}

func TestService_ListRecent_OrdersByUpdatedDesc(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	firstPath, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "First",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	time.Sleep(10 * time.Millisecond)
	_, err = service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Second",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	// Modify the first document so it becomes the most recently updated.
	time.Sleep(10 * time.Millisecond)
	_, err = service.Save(context.Background(), SaveRequest{
		Path:         firstPath,
		ProjectAlias: "@test",
		Title:        "First (edited)",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	docs, err := service.ListRecent(context.Background(), 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(docs), 2)
	assert.Equal(t, firstPath, docs[0].Path, "most recently modified document should come first")
}

func TestService_ListByProject_Pagination(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	for i := 1; i <= 5; i++ {
		req := SaveRequest{
			ProjectAlias: "@test",
			Title:        "Document " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
		}
		_, err := service.Save(context.Background(), req)
		require.NoError(t, err)
	}

	page1, err := service.ListByProject(context.Background(), "@test", false, 2, 0)
	require.NoError(t, err)
	assert.Len(t, page1, 2)

	page2, err := service.ListByProject(context.Background(), "@test", false, 2, 2)
	require.NoError(t, err)
	assert.Len(t, page2, 2)

	page3, err := service.ListByProject(context.Background(), "@test", false, 2, 4)
	require.NoError(t, err)
	assert.Len(t, page3, 1)

	rest, err := service.ListByProject(context.Background(), "@test", false, math.MaxInt, 1)
	require.NoError(t, err)
	assert.Len(t, rest, 4, "a huge limit must return the remaining documents, not overflow")
}

func TestService_ListByProject_EmptyAlias(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	_, err := service.ListByProject(context.Background(), "", false, 10, 0)
	assert.Error(t, err, "Expected error for empty project_alias")
}

func TestService_ListByProject_PrunesMissingFileMetadata(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Ghost Document",
		Blocks:       []BlockNoteBlock{},
	}
	path, err := service.Save(context.Background(), req)
	require.NoError(t, err)

	err = service.fm.DeleteFile(path)
	require.NoError(t, err)

	docs, err := service.ListByProject(context.Background(), "@test", false, 10, 0)
	require.NoError(t, err)
	assert.Empty(t, docs, "missing-file document should be pruned from dashboard list")

	_, err = service.store.GetByPathIncludingDeleted(context.Background(), path)
	assert.Error(t, err, "stale metadata should be removed when file is missing")
}

func TestService_SoftDelete(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "To Delete",
		Blocks:       []BlockNoteBlock{},
	}

	path, _ := service.Save(context.Background(), req)

	err := service.SoftDelete(context.Background(), path)
	require.NoError(t, err, "SoftDelete() failed")

	docs, _ := service.ListByProject(context.Background(), "@test", false, 10, 0)
	for _, d := range docs {
		assert.NotEqual(t, path, d.Path, "Deleted document found in active list")
	}
}

func TestService_SoftDelete_EmptyPath(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	err := service.SoftDelete(context.Background(), "")
	assert.Error(t, err, "Expected error for empty path")
}

func TestService_Restore(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "To Restore",
		Blocks:       []BlockNoteBlock{},
	}

	path, _ := service.Save(context.Background(), req)
	service.SoftDelete(context.Background(), path)

	err := service.Restore(context.Background(), path)
	require.NoError(t, err, "Restore() failed")

	docs, _ := service.ListByProject(context.Background(), "@test", false, 10, 0)
	found := false
	for _, d := range docs {
		if d.Path == path {
			found = true
		}
	}
	assert.True(t, found, "Restored document not found in active list")
}

func TestService_Restore_EmptyPath(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	err := service.Restore(context.Background(), "")
	assert.Error(t, err, "Expected error for empty path")
}

func TestService_HardDelete(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "To Hard Delete",
		Blocks:       []BlockNoteBlock{},
	}

	path, err := service.Save(context.Background(), req)
	require.NoError(t, err, "Save() failed")

	err = service.HardDelete(context.Background(), path)
	require.NoError(t, err, "HardDelete() failed")

	_, err = service.Get(context.Background(), path)
	assert.Error(t, err, "Expected error getting hard deleted document")

	exists, _ := service.fm.FileExists(path)
	assert.False(t, exists, "Document file should not exist after hard delete")
}

func TestService_HardDelete_EmptyPath(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	err := service.HardDelete(context.Background(), "")
	assert.Error(t, err, "Expected error for empty path")
}

func TestService_HardDelete_RemovesFromVault(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Vault Test",
		Blocks:       []BlockNoteBlock{},
	}

	path, _ := service.Save(context.Background(), req)

	exists, _ := service.fm.FileExists(path)
	require.True(t, exists, "File should exist before deletion")

	err := service.HardDelete(context.Background(), path)
	require.NoError(t, err, "HardDelete() failed")

	exists, _ = service.fm.FileExists(path)
	assert.False(t, exists, "File should not exist after hard delete")
}

func TestService_HardDelete_MissingFileStillDeletesMetadata(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Missing File Delete",
		Blocks:       []BlockNoteBlock{},
	}
	path, err := service.Save(context.Background(), req)
	require.NoError(t, err)

	err = service.fm.DeleteFile(path)
	require.NoError(t, err)

	err = service.HardDelete(context.Background(), path)
	require.NoError(t, err, "HardDelete should succeed even if file was already missing")

	_, err = service.store.GetByPathIncludingDeleted(context.Background(), path)
	assert.Error(t, err, "metadata should be removed even when file is missing")
}

func TestService_HardDeleteBatch(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	var paths []string
	for i := 1; i <= 3; i++ {
		req := SaveRequest{
			ProjectAlias: "@test",
			Title:        "Batch Delete " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
		}
		path, err := service.Save(context.Background(), req)
		require.NoError(t, err)
		paths = append(paths, path)
	}

	err := service.HardDeleteBatch(context.Background(), paths)
	require.NoError(t, err, "HardDeleteBatch() failed")

	for _, path := range paths {
		_, err := service.Get(context.Background(), path)
		assert.Error(t, err, "Expected error getting hard deleted document")
	}
}

func TestService_HardDeleteBatch_EmptyPaths(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	err := service.HardDeleteBatch(context.Background(), []string{})
	assert.Error(t, err, "Expected error for empty paths")
}

func TestService_HardDeleteBatch_PartialFailure(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Valid Document",
		Blocks:       []BlockNoteBlock{},
	}
	validPath, _ := service.Save(context.Background(), req)

	paths := []string{
		validPath,
		"projects/@test/invalid-doc.json",
	}

	err := service.HardDeleteBatch(context.Background(), paths)
	assert.Error(t, err, "Expected error for batch with invalid path")

	_, err = service.Get(context.Background(), validPath)
	assert.NoError(t, err, "Valid document should still exist after failed batch")
}

func TestService_HardDeleteByProject(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	for i := 1; i <= 3; i++ {
		req := SaveRequest{
			ProjectAlias: "@test",
			Title:        "Project Doc " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
		}
		_, err := service.Save(context.Background(), req)
		require.NoError(t, err)
	}

	err := service.HardDeleteByProject(context.Background(), "@test")
	require.NoError(t, err, "HardDeleteByProject() failed")

	result, err := service.ListByProject(context.Background(), "@test", false, 100, 0)
	require.NoError(t, err)
	assert.Empty(t, result, "All documents should be hard deleted")
}

func TestService_HardDeleteByProject_IncludesSoftDeleted(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	var paths []string
	for i := 1; i <= 3; i++ {
		req := SaveRequest{
			ProjectAlias: "@test",
			Title:        "Mixed Doc " + string(rune('0'+i)),
			Blocks:       []BlockNoteBlock{},
		}
		path, err := service.Save(context.Background(), req)
		require.NoError(t, err)
		paths = append(paths, path)
	}

	err := service.SoftDelete(context.Background(), paths[0])
	require.NoError(t, err, "SoftDelete() failed")

	err = service.HardDeleteByProject(context.Background(), "@test")
	require.NoError(t, err, "HardDeleteByProject() failed")

	for _, path := range paths {
		_, err := service.Get(context.Background(), path)
		assert.Error(t, err, "All documents (active and soft-deleted) should be hard deleted")
	}
}

func TestService_HardDeleteByProject_EmptyAlias(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	err := service.HardDeleteByProject(context.Background(), "")
	assert.Error(t, err, "Expected error for empty project alias")
}

func setupServiceTestWithTwoProjects(t *testing.T) (*Service, *vault.Vault, func()) {
	database := testutil.SetupTestDB(t)

	tmpDir := t.TempDir()
	v, err := vault.New(vault.Config{RootPath: tmpDir})
	require.NoError(t, err, "failed to create vault")

	projectStore := project.NewStore(database)

	p1, err := project.New("Test", "@test", "", "")
	require.NoError(t, err)
	p1, err = projectStore.Create(context.Background(), p1)
	require.NoError(t, err)

	p2, err := project.New("Other", "@other", "", "")
	require.NoError(t, err)
	p2, err = projectStore.Create(context.Background(), p2)
	require.NoError(t, err)

	docStore := NewStore(database)
	fm := NewFileManager(v)

	idx := &mockIndexer{
		store: docStore,
		fm:    fm,
	}

	projectCache := &mockProjectCache{
		projects: map[string]*project.Project{
			p1.Alias: p1,
			p2.Alias: p2,
		},
	}

	service := NewService(database, docStore, v, idx, projectCache, events.NewEventBus(), nil, git.NewOperationLock())

	cleanup := func() {
		logger.Close()
		testutil.CleanupTestDB(t, database)
	}

	return service, v, cleanup
}

func TestService_MoveToProject_Success(t *testing.T) {
	service, v, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Doc to Move",
		Blocks:       []BlockNoteBlock{},
		Tags:         []string{},
	}
	docPath, err := service.Save(context.Background(), req)
	require.NoError(t, err)

	newPath, err := service.MoveToProject(context.Background(), docPath, "@other")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(newPath, "projects/@other/"), "moved doc should live under the target project: %s", newPath)

	oldExists, err := service.fm.FileExists(docPath)
	require.NoError(t, err)
	assert.False(t, oldExists, "old file should be removed")
	newExists, err := service.fm.FileExists(newPath)
	require.NoError(t, err)
	assert.True(t, newExists, "new file should exist")

	doc, err := service.Get(context.Background(), newPath)
	require.NoError(t, err)
	assert.Equal(t, "@other", doc.ProjectAlias, "DB project_alias should be updated")
	assert.Equal(t, "@other", doc.File.Meta.Project, "file meta.project should be updated")

	_, err = service.Get(context.Background(), docPath)
	assert.Error(t, err, "old path should no longer resolve")

	require.NoError(t, os.RemoveAll(v.ProjectPath("@test")))
	_, err = service.Get(context.Background(), newPath)
	assert.NoError(t, err, "deleting the source project dir must not delete the moved doc")
}

func TestService_MoveToProject_CopiesAndRewritesAssets(t *testing.T) {
	service, v, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	info, err := asset.WriteAsset(v, "@test", []byte("fake image bytes"), ".png")
	require.NoError(t, err)
	sourceRef := "/assets/@test/" + info.Hash + info.Ext

	docPath, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "With Image",
		Blocks: []BlockNoteBlock{{
			ID:   "outer",
			Type: "paragraph",
			Children: []BlockNoteBlock{{
				ID:    "img",
				Type:  "image",
				Props: map[string]any{"url": sourceRef},
			}},
		}},
	})
	require.NoError(t, err)

	newPath, err := service.MoveToProject(context.Background(), docPath, "@other")
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(v.ProjectPath("@test")))

	file, err := service.fm.ReadFile(newPath)
	require.NoError(t, err)
	assert.Equal(t, "/assets/@other/"+info.Hash+info.Ext, file.Blocks[0].Children[0].Props["url"])
	data, err := asset.ReadAsset(v, "@other", info.Hash, info.Ext)
	require.NoError(t, err, "asset should be copied into the target project")
	assert.Equal(t, []byte("fake image bytes"), data)
}

func TestService_MoveToProject_CopiesCanvasAssets(t *testing.T) {
	service, v, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	info, err := asset.WriteAsset(v, "@test", []byte("canvas image"), ".png")
	require.NoError(t, err)

	docPath, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Canvas",
		Kind:         DocumentKindCanvas,
		Scene:        json.RawMessage(`{"elements":[]}`),
		Assets:       map[string]string{"file1": "/assets/@test/" + info.Hash + info.Ext},
	})
	require.NoError(t, err)

	newPath, err := service.MoveToProject(context.Background(), docPath, "@other")
	require.NoError(t, err)

	file, err := service.fm.ReadFile(newPath)
	require.NoError(t, err)
	assert.Equal(t, "/assets/@other/"+info.Hash+info.Ext, file.Assets["file1"])
	exists, err := asset.AssetExists(v, "@other", info.Hash, info.Ext)
	require.NoError(t, err)
	assert.True(t, exists)
}

type recordingWatcher struct {
	hashes map[string]string
}

func (r *recordingWatcher) NoteAppWrite(relPath, contentHash string) {
	r.hashes[relPath] = contentHash
}

func TestService_MoveToProject_NotesAppWrite(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	docPath, err := service.Save(context.Background(), SaveRequest{
		ProjectAlias: "@test",
		Title:        "Watched",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	rec := &recordingWatcher{hashes: map[string]string{}}
	service.watcher = rec

	newPath, err := service.MoveToProject(context.Background(), docPath, "@other")
	require.NoError(t, err)

	hash, err := service.GetDocumentHash(context.Background(), newPath)
	require.NoError(t, err)
	assert.Equal(t, hash, rec.hashes[newPath], "move write must be reported to the watcher")
}

func TestService_MoveToProject_SameProject(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Stay Put",
		Blocks:       []BlockNoteBlock{},
	}
	docPath, err := service.Save(context.Background(), req)
	require.NoError(t, err)

	_, err = service.MoveToProject(context.Background(), docPath, "@test")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already in the target project")
}

func TestService_MoveToProject_InvalidPath(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	_, err := service.MoveToProject(context.Background(), "", "@other")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "path is required")
}

func TestService_MoveToProject_InvalidAlias(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	_, err := service.MoveToProject(context.Background(), "projects/@test/doc-abc.json", "bad-alias")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid target alias")
}

func TestService_MoveToProject_NonexistentProject(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	req := SaveRequest{
		ProjectAlias: "@test",
		Title:        "Test Doc",
		Blocks:       []BlockNoteBlock{},
	}
	docPath, err := service.Save(context.Background(), req)
	require.NoError(t, err)

	_, err = service.MoveToProject(context.Background(), docPath, "@nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "target project not found")
}

func TestService_MoveToProject_NonexistentDocument(t *testing.T) {
	service, _, cleanup := setupServiceTestWithTwoProjects(t)
	defer cleanup()

	_, err := service.MoveToProject(context.Background(), "projects/@test/doc-doesnotexist.json", "@other")
	assert.Error(t, err)
}

func TestService_HardDelete_ArchivedDocument(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	ctx := context.Background()
	path, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: "Archived", Blocks: []BlockNoteBlock{}})
	require.NoError(t, err)
	require.NoError(t, service.SoftDelete(ctx, path))

	require.NoError(t, service.HardDelete(ctx, path))

	exists, err := service.fm.FileExists(path)
	require.NoError(t, err)
	assert.False(t, exists, "archived file should be deleted")
	_, err = service.store.GetByPathIncludingDeleted(ctx, path)
	assert.Error(t, err, "archived row should be deleted")
}

func TestService_HardDeleteBatch_FileDeleteFailureKeepsRow(t *testing.T) {
	service, v, cleanup := setupServiceTest(t)
	defer cleanup()

	ctx := context.Background()
	path1, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: "One", Blocks: []BlockNoteBlock{}})
	require.NoError(t, err)
	path2, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: "Two", Blocks: []BlockNoteBlock{}})
	require.NoError(t, err)

	undeletable, err := v.DocumentPath(path1)
	require.NoError(t, err)
	require.NoError(t, os.Remove(undeletable))
	require.NoError(t, os.MkdirAll(filepath.Join(undeletable, "child"), 0o755))

	err = service.HardDeleteBatch(ctx, []string{path1, path2})
	require.Error(t, err, "a file that cannot be removed must fail the batch")

	_, err = service.store.GetByPathIncludingDeleted(ctx, path1)
	assert.NoError(t, err, "row must survive a failed batch")
	_, err = service.store.GetByPathIncludingDeleted(ctx, path2)
	assert.NoError(t, err, "row must survive a failed batch")
}

func TestService_HardDeleteBatch_LaterFileFailureKeepsEarlierFiles(t *testing.T) {
	service, v, cleanup := setupServiceTest(t)
	defer cleanup()

	ctx := context.Background()
	var paths []string
	contents := map[string][]byte{}
	for _, title := range []string{"One", "Two", "Three"} {
		path, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: title, Blocks: []BlockNoteBlock{}})
		require.NoError(t, err)
		abs, err := v.DocumentPath(path)
		require.NoError(t, err)
		data, err := os.ReadFile(abs)
		require.NoError(t, err)
		contents[path] = data
		paths = append(paths, path)
	}

	abs2, err := v.DocumentPath(paths[1])
	require.NoError(t, err)
	require.NoError(t, os.Remove(abs2))
	require.NoError(t, os.MkdirAll(filepath.Join(abs2, "child"), 0o755))

	err = service.HardDeleteBatch(ctx, paths)
	require.Error(t, err, "an undeletable file must fail the batch")

	for _, path := range paths {
		_, err := service.store.GetByPathIncludingDeleted(ctx, path)
		assert.NoError(t, err, "row %s must survive a failed batch", path)
	}
	for _, path := range []string{paths[0], paths[2]} {
		abs, err := v.DocumentPath(path)
		require.NoError(t, err)
		data, err := os.ReadFile(abs)
		require.NoError(t, err, "file %s must survive a failed batch", path)
		assert.Equal(t, contents[path], data)
	}
}

func TestService_Restore_ActiveDocumentErrors(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	ctx := context.Background()
	path, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: "Active", Blocks: []BlockNoteBlock{}})
	require.NoError(t, err)

	err = service.Restore(ctx, path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not deleted")
}

func TestService_ListByProject_ZeroLimitReturnsAllWithTags(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	ctx := context.Background()
	var taggedPath string
	for i := range 60 {
		path, err := service.Save(ctx, SaveRequest{ProjectAlias: "@test", Title: fmt.Sprintf("Doc %d", i), Blocks: []BlockNoteBlock{}})
		require.NoError(t, err)
		if i == 0 {
			taggedPath = path
		}
	}
	_, err := service.db.ExecContext(ctx, `INSERT INTO tag (name) VALUES ('a'), ('b')`)
	require.NoError(t, err)
	_, err = service.db.ExecContext(ctx, `INSERT INTO doc_tag (path, tag) VALUES (?, 'b'), (?, 'a')`, taggedPath, taggedPath)
	require.NoError(t, err)

	docs, err := service.ListByProject(ctx, "@test", false, 0, 0)
	require.NoError(t, err)
	require.Len(t, docs, 60, "limit 0 must return every document")

	for _, d := range docs {
		if d.Path == taggedPath {
			assert.Equal(t, []string{"a", "b"}, d.Tags)
		} else {
			assert.Empty(t, d.Tags)
		}
	}
}

func TestService_ListByProject_RejectsNegativePagination(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	_, err := service.ListByProject(context.Background(), "@test", false, -1, 0)
	assert.Error(t, err)
	_, err = service.ListByProject(context.Background(), "@test", false, 10, -1)
	assert.Error(t, err)
}

func TestService_ArchiveFlagPersistedInFile(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()
	ctx := context.Background()

	rec := &recordingWatcher{hashes: map[string]string{}}
	service.watcher = rec

	path, err := service.Save(ctx, SaveRequest{
		ProjectAlias: "@test",
		Title:        "Archivable",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	require.NoError(t, service.SoftDelete(ctx, path))
	file, err := service.fm.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, file.Meta.Archived, "SoftDelete must persist archived:true in the file")
	hash, err := service.GetDocumentHash(ctx, path)
	require.NoError(t, err)
	assert.Equal(t, hash, rec.hashes[path], "archive write must be reported to the watcher")

	require.NoError(t, service.Restore(ctx, path))
	file, err = service.fm.ReadFile(path)
	require.NoError(t, err)
	assert.False(t, file.Meta.Archived, "Restore must clear the archived flag in the file")
}

func TestService_Save_PreservesArchivedFlag(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()
	ctx := context.Background()

	path, err := service.Save(ctx, SaveRequest{
		ProjectAlias: "@test",
		Title:        "Archived Edit",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)
	_, err = service.fm.SetArchived(path, true)
	require.NoError(t, err)

	_, err = service.Save(ctx, SaveRequest{
		Path:         path,
		ProjectAlias: "@test",
		Title:        "Archived Edit 2",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	file, err := service.fm.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, file.Meta.Archived, "a save must never drop the archived flag")
}

func TestService_SoftDeleteByProject_PersistsArchivedFlag(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()
	ctx := context.Background()

	path, err := service.Save(ctx, SaveRequest{
		ProjectAlias: "@test",
		Title:        "In Project",
		Blocks:       []BlockNoteBlock{},
	})
	require.NoError(t, err)

	require.ErrorContains(t, service.SoftDeleteByProject(ctx, "@test"), "not archived")

	_, err = service.db.ExecContext(ctx, `UPDATE project SET deleted_at = strftime('%Y-%m-%d %H:%M:%f', 'now') WHERE alias = '@test'`)
	require.NoError(t, err)
	require.NoError(t, service.SoftDeleteByProject(ctx, "@test"))
	file, err := service.fm.ReadFile(path)
	require.NoError(t, err)
	assert.True(t, file.Meta.Archived)
}

func TestService_Save_WaitsForGitOperation(t *testing.T) {
	service, _, cleanup := setupServiceTest(t)
	defer cleanup()

	release, _, ok := service.gitLock.TryAcquire("auto-sync")
	require.True(t, ok)

	saved := make(chan error, 1)
	go func() {
		_, err := service.Save(context.Background(), SaveRequest{ProjectAlias: "@test", Title: "During rebase", Blocks: []BlockNoteBlock{}})
		saved <- err
	}()

	select {
	case err := <-saved:
		t.Fatalf("Save must wait while a git operation holds the lock, returned %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	release()
	select {
	case err := <-saved:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Save did not resume after the git operation released the lock")
	}
}
