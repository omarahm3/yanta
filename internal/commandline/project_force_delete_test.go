package commandline

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/git"
	"yanta/internal/project"
	"yanta/internal/testutil"
	"yanta/internal/vault"
)

type noopIndexer struct{}

func (noopIndexer) IndexDocument(context.Context, string) error   { return nil }
func (noopIndexer) ReindexDocument(context.Context, string) error { return nil }
func (noopIndexer) RemoveDocument(context.Context, string) error  { return nil }
func (noopIndexer) IndexDocumentFile(context.Context, string, *document.DocumentFile) error {
	return nil
}

type projectCommandTestEnv struct {
	cmds           *ProjectCommands
	projectService *project.Service
	documentStore  *document.Store
	vault          *vault.Vault
	cleanup        func()
}

func setupProjectCommandTest(t *testing.T) projectCommandTestEnv {
	t.Helper()

	db := testutil.SetupTestDB(t)

	tempDir := t.TempDir()
	v, err := vault.New(vault.Config{RootPath: tempDir})
	require.NoError(t, err)

	projectStore := project.NewStore(db)
	projectCache := project.NewCache(projectStore)
	projectService := project.NewService(db, projectStore, projectCache, v, nil, events.NewEventBus())

	docStore := document.NewStore(db)

	idx := noopIndexer{}
	docService := document.NewService(db, docStore, v, idx, projectCache, events.NewEventBus(), nil, git.NewOperationLock())

	cmds := NewProjectCommands(
		projectService,
		docService,
		v,
		git.NewMockSyncManager(),
	)

	cleanup := func() {
		testutil.CleanupTestDB(t, db)
	}

	return projectCommandTestEnv{
		cmds:           cmds,
		projectService: projectService,
		documentStore:  docStore,
		vault:          v,
		cleanup:        cleanup,
	}
}

func createDocWithFile(t *testing.T, env projectCommandTestEnv, path, alias, title string) {
	t.Helper()
	require.NoError(t, document.NewFileWriter(env.vault).WriteFile(path, document.NewDocumentFile(alias, title, nil)))
	_, err := env.documentStore.Create(context.Background(), document.New(path, alias, title))
	require.NoError(t, err)
}

func requireDocFileArchived(t *testing.T, env projectCommandTestEnv, path string, archived bool) {
	t.Helper()
	file, err := document.NewFileReader(env.vault).ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, archived, file.Meta.Archived)
}

func TestProjectCommands_DeleteForceSoftDeletesProject(t *testing.T) {
	env := setupProjectCommandTest(t)
	defer env.cleanup()

	projectID, err := env.projectService.Create(context.Background(), "Force Soft", "force", "", "")
	require.NoError(t, err)

	result, err := env.cmds.Parse("delete @force --force")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Data)
	require.False(t, result.Data.RequiresConfirmation)
	require.Equal(t, []string{"--force"}, result.Data.Flags)

	// ensure project can be restored, indicating soft deletion
	err = env.projectService.Restore(context.Background(), projectID)
	require.NoError(t, err)
}

func TestProjectCommands_DeleteForceSoftDeletesDocuments(t *testing.T) {
	env := setupProjectCommandTest(t)
	defer env.cleanup()

	projectID, err := env.projectService.Create(
		context.Background(),
		"Force Soft Docs",
		"forcedocs",
		"",
		"",
	)
	require.NoError(t, err)

	createDocWithFile(t, env, "projects/@forcedocs/doc-1.json", "@forcedocs", "Doc 1")

	result, err := env.cmds.Parse("delete @forcedocs --force")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Data)
	require.False(t, result.Data.RequiresConfirmation)
	require.Equal(t, []string{"--force"}, result.Data.Flags)

	requireDocFileArchived(t, env, "projects/@forcedocs/doc-1.json", true)

	unarchiveResult, err := env.cmds.Parse("unarchive @forcedocs")
	require.NoError(t, err)
	require.True(t, unarchiveResult.Success, unarchiveResult.Message)
	_, err = env.projectService.Get(context.Background(), projectID)
	require.NoError(t, err)

	storedDoc, err := env.documentStore.GetByPathIncludingDeleted(
		context.Background(),
		"projects/@forcedocs/doc-1.json",
	)
	require.NoError(t, err)
	require.Empty(t, storedDoc.DeletedAt)
	requireDocFileArchived(t, env, "projects/@forcedocs/doc-1.json", false)
}

func TestProjectCommands_DeleteSoftDeletesProject(t *testing.T) {
	env := setupProjectCommandTest(t)
	defer env.cleanup()

	projectID, err := env.projectService.Create(context.Background(), "Soft Delete", "soft", "", "")
	require.NoError(t, err)

	result, err := env.cmds.Parse("delete @soft")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Data)
	require.True(t, result.Data.RequiresConfirmation)
	require.Equal(t, "delete @soft --force", result.Data.ConfirmationCommand)

	// project should still be active since confirmation not issued
	_, err = env.projectService.Get(context.Background(), projectID)
	require.NoError(t, err)

	confirmResult, err := env.cmds.Parse(result.Data.ConfirmationCommand)
	require.NoError(t, err)
	require.True(t, confirmResult.Success)

	err = env.projectService.Restore(context.Background(), projectID)
	require.NoError(t, err)
}

func TestProjectCommands_DeleteSoftDeletesDocuments(t *testing.T) {
	env := setupProjectCommandTest(t)
	defer env.cleanup()

	projectID, err := env.projectService.Create(
		context.Background(),
		"Soft Delete Docs",
		"softdocs",
		"",
		"",
	)
	require.NoError(t, err)

	createDocWithFile(t, env, "projects/@softdocs/doc-1.json", "@softdocs", "Doc 1")

	result, err := env.cmds.Parse("delete @softdocs")
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NotNil(t, result.Data)
	require.True(t, result.Data.RequiresConfirmation)
	require.Equal(t, "delete @softdocs --force", result.Data.ConfirmationCommand)

	// documents should not be soft deleted yet
	storedDocActive, err := env.documentStore.GetByPath(
		context.Background(),
		"projects/@softdocs/doc-1.json",
	)
	require.NoError(t, err)
	require.Empty(t, storedDocActive.DeletedAt)

	confirmResult, err := env.cmds.Parse(result.Data.ConfirmationCommand)
	require.NoError(t, err)
	require.True(t, confirmResult.Success)

	unarchiveResult, err := env.cmds.Parse("unarchive @softdocs")
	require.NoError(t, err)
	require.True(t, unarchiveResult.Success, unarchiveResult.Message)
	_, err = env.projectService.Get(context.Background(), projectID)
	require.NoError(t, err)

	storedDoc, err := env.documentStore.GetByPathIncludingDeleted(
		context.Background(),
		"projects/@softdocs/doc-1.json",
	)
	require.NoError(t, err)
	require.Empty(t, storedDoc.DeletedAt)
	requireDocFileArchived(t, env, "projects/@softdocs/doc-1.json", false)
}

func TestProjectCommands_UnarchiveRestoresOnlyProjectArchivedDocs(t *testing.T) {
	env := setupProjectCommandTest(t)
	defer env.cleanup()
	ctx := context.Background()

	_, err := env.projectService.Create(ctx, "Mixed", "mixed", "", "")
	require.NoError(t, err)

	createDocWithFile(t, env, "projects/@mixed/doc-1.json", "@mixed", "Doc 1")
	createDocWithFile(t, env, "projects/@mixed/doc-2.json", "@mixed", "Doc 2")
	require.NoError(t, env.documentStore.SoftDelete(ctx, "projects/@mixed/doc-2.json"))
	// deleted_at has millisecond resolution; keep doc-2's timestamp distinct from the project's.
	time.Sleep(2 * time.Millisecond)

	result, err := env.cmds.Parse("delete @mixed --force")
	require.NoError(t, err)
	require.True(t, result.Success, result.Message)

	result, err = env.cmds.Parse("unarchive @mixed")
	require.NoError(t, err)
	require.True(t, result.Success, result.Message)

	doc1, err := env.documentStore.GetByPathIncludingDeleted(ctx, "projects/@mixed/doc-1.json")
	require.NoError(t, err)
	require.Empty(t, doc1.DeletedAt)
	requireDocFileArchived(t, env, "projects/@mixed/doc-1.json", false)

	doc2, err := env.documentStore.GetByPathIncludingDeleted(ctx, "projects/@mixed/doc-2.json")
	require.NoError(t, err)
	require.NotEmpty(t, doc2.DeletedAt)
}
