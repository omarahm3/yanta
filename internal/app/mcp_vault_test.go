package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"yanta/internal/asset"
	"yanta/internal/blocktype"
	"yanta/internal/config"
	"yanta/internal/db"
	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/indexer"
	"yanta/internal/journal"
	"yanta/internal/link"
	"yanta/internal/project"
	"yanta/internal/search"
	"yanta/internal/tag"
	"yanta/internal/testenv"
	"yanta/internal/vault"

	"github.com/stretchr/testify/require"
)

type testMCPVault struct {
	*mcpVault
	vault *vault.Vault
}

func newTestMCPVault(t *testing.T) *testMCPVault {
	t.Helper()
	testenv.SetTestAppHome(t, t.TempDir())
	config.ResetForTesting()
	t.Cleanup(config.ResetForTesting)

	database, err := db.OpenDB(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.CloseDB(database) })
	require.NoError(t, db.RunMigrations(database))

	v, err := vault.New(vault.Config{RootPath: t.TempDir()})
	require.NoError(t, err)

	bus := events.NewEventBus()
	projectStore := project.NewStore(database)
	documentStore := document.NewStore(database)
	tagStore := tag.NewStore(database)
	ftsStore := search.NewStore(database)
	idx := indexer.New(database, v, documentStore, projectStore, ftsStore, tagStore,
		link.NewStore(database), asset.NewStore(database), git.NewMockSyncManager(), bus)

	projectCache := project.NewCache(projectStore)
	projectService := project.NewService(database, projectStore, projectCache, v, nil, bus)
	documentService := document.NewService(database, documentStore, v, idx, projectCache, bus, nil, git.NewOperationLock())
	journalService := journal.NewService(v, bus, ftsStore)
	journalService.SetDocumentSaver(documentService)

	m := &mcpVault{
		documents:    documentService,
		search:       search.NewService(database, bus),
		projects:     projectService,
		projectCache: projectCache,
		journal:      journalService,
		tags:         tag.NewService(database, tagStore, document.NewFileManager(v), documentService, bus),
	}
	_, err = projectService.Create(context.Background(), "Work", "@work", "", "")
	require.NoError(t, err)
	return &testMCPVault{mcpVault: m, vault: v}
}

func (tv *testMCPVault) blocks(t *testing.T, path string) []document.BlockNoteBlock {
	t.Helper()
	doc, err := tv.documents.Get(context.Background(), path)
	require.NoError(t, err)
	require.NotNil(t, doc.File)
	return doc.File.Blocks
}

func (tv *testMCPVault) title(t *testing.T, path string) string {
	t.Helper()
	doc, err := tv.documents.Get(context.Background(), path)
	require.NoError(t, err)
	return doc.File.Meta.Title
}

func requireH1(t *testing.T, blk document.BlockNoteBlock, want string) {
	t.Helper()
	require.Equal(t, blocktype.Heading, blk.Type)
	require.Equal(t, float64(1), blk.Props["level"])
	var content []document.BlockNoteContent
	require.NoError(t, json.Unmarshal(blk.Content, &content))
	require.Len(t, content, 1)
	require.Equal(t, want, content[0].Text)
}

func TestMCPVault_TitleKeepsH1InSync(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()

	path, err := tv.CreateDocument(ctx, "@work", "Meeting 12/20", "- item", nil)
	require.NoError(t, err)
	created := tv.blocks(t, path)
	require.Len(t, created, 2)
	requireH1(t, created[0], "Meeting 12/20")

	newTitle := "New name"
	require.NoError(t, tv.UpdateDocument(ctx, path, &newTitle, nil, nil))
	updated := tv.blocks(t, path)
	require.Len(t, updated, len(created))
	requireH1(t, updated[0], "New name")
	require.Equal(t, "New name", tv.title(t, path))
}

func TestMCPVault_MarkdownH1BecomesTitle(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()

	path, err := tv.CreateDocument(ctx, "@work", "Old", "# Ignored\n\nbody", nil)
	require.NoError(t, err)
	created := tv.blocks(t, path)
	require.Len(t, created, 2)
	requireH1(t, created[0], "Old")

	md := "# From markdown\n\nnew body"
	require.NoError(t, tv.UpdateDocument(ctx, path, nil, &md, nil))
	requireH1(t, tv.blocks(t, path)[0], "From markdown")
	require.Equal(t, "From markdown", tv.title(t, path))

	noH1 := "just text"
	require.NoError(t, tv.UpdateDocument(ctx, path, nil, &noH1, nil))
	blocks := tv.blocks(t, path)
	require.Len(t, blocks, 2)
	requireH1(t, blocks[0], "From markdown")
	require.Equal(t, "From markdown", tv.title(t, path))
}

func TestMCPVault_HardDeleteDisabledByDefault(t *testing.T) {
	testenv.SetTestAppHome(t, t.TempDir())
	config.ResetForTesting()
	t.Cleanup(config.ResetForTesting)

	err := (&mcpVault{}).DeleteDocument(context.Background(), "projects/@work/doc-x.json", true)
	require.ErrorContains(t, err, "allow_hard_delete")
}

func TestMCPVault_UpdateTitleOnlyPreservesBody(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()

	path, err := tv.CreateDocument(ctx, "@work", "Notes", "para **bold**\n\n- a\n- b\n\n```go\nx := 1\n```", nil)
	require.NoError(t, err)
	before, err := json.Marshal(tv.blocks(t, path)[1:])
	require.NoError(t, err)

	title := "Renamed"
	require.NoError(t, tv.UpdateDocument(ctx, path, &title, nil, nil))
	blocks := tv.blocks(t, path)
	requireH1(t, blocks[0], "Renamed")
	after, err := json.Marshal(blocks[1:])
	require.NoError(t, err)
	require.JSONEq(t, string(before), string(after))
}

func TestMCPVault_UpdateCanvasTitle(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()

	scene := json.RawMessage(`{"elements":[{"id":"e1","type":"rectangle"}],"appState":{}}`)
	path, err := tv.documents.Save(ctx, document.SaveRequest{
		ProjectAlias: "@work", Title: "Board", Kind: document.DocumentKindCanvas, Scene: scene,
	})
	require.NoError(t, err)

	title := "Board v2"
	require.NoError(t, tv.UpdateDocument(ctx, path, &title, nil, nil))
	doc, err := tv.documents.Get(ctx, path)
	require.NoError(t, err)
	require.Equal(t, document.DocumentKindCanvas, doc.File.Kind)
	require.Equal(t, "Board v2", doc.File.Meta.Title)
	require.JSONEq(t, string(scene), string(doc.File.Scene))

	md := "text"
	require.ErrorContains(t, tv.UpdateDocument(ctx, path, nil, &md, nil), "canvas")
}

func TestMCPVault_MarkdownImageRoundTrip(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()

	path, err := tv.CreateDocument(ctx, "@work", "Pics", "intro", nil)
	require.NoError(t, err)
	md := "intro edited\n\n![alt](/assets/@work/abc.png)"
	require.NoError(t, tv.UpdateDocument(ctx, path, nil, &md, nil))

	got, err := tv.GetDocument(ctx, path)
	require.NoError(t, err)
	require.NoError(t, tv.UpdateDocument(ctx, path, nil, &got.Markdown, nil))

	blocks := tv.blocks(t, path)
	require.Len(t, blocks, 3)
	require.Equal(t, blocktype.Image, blocks[2].Type)
	require.Equal(t, "/assets/@work/abc.png", blocks[2].Props["url"])
	require.Equal(t, "alt", blocks[2].Props["caption"])
}

func TestMCPVault_AppendJournalUnknownProject(t *testing.T) {
	tv := newTestMCPVault(t)

	_, err := tv.AppendJournal(context.Background(), "@nope", "entry", nil, "")
	require.ErrorContains(t, err, "@nope")
	_, statErr := os.Stat(tv.vault.ProjectPath("@nope"))
	require.True(t, os.IsNotExist(statErr), "journal append created %s", tv.vault.ProjectPath("@nope"))
}

func TestMCPVault_HardDeleteArchived(t *testing.T) {
	tv := newTestMCPVault(t)
	ctx := context.Background()
	require.NoError(t, config.SetMCPConfig(config.MCPConfig{AllowHardDelete: true}))

	path, err := tv.CreateDocument(ctx, "@work", "Doomed", "bye", nil)
	require.NoError(t, err)
	require.NoError(t, tv.DeleteDocument(ctx, path, false))
	require.NoError(t, tv.DeleteDocument(ctx, path, true))

	abs, err := tv.vault.DocumentPath(path)
	require.NoError(t, err)
	_, statErr := os.Stat(abs)
	require.True(t, os.IsNotExist(statErr))
	_, err = tv.documents.Get(ctx, path)
	require.Error(t, err)
}
