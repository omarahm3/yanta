package journal

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_RejectsTraversalAliasesAndDates(t *testing.T) {
	v, tmpDir := setupTestVault(t)
	defer cleanupTestVault(tmpDir)
	store := NewStore(v)

	const evil = `..\..\evil`

	err := store.WriteFile(evil, "2026-01-02", NewJournalFile(evil, "2026-01-02"))
	require.Error(t, err, "traversal alias must be rejected")

	_, err = store.ReadFile(evil, "2026-01-02")
	require.Error(t, err)

	require.Error(t, store.DeleteFile(evil, "2026-01-02"))
	assert.False(t, store.Exists(evil, "2026-01-02"))
	_, err = store.ListDates(evil)
	require.Error(t, err)

	err = store.WriteFile("@personal", evil, NewJournalFile("@personal", evil))
	require.Error(t, err, "traversal date must be rejected")

	assert.NoDirExists(t, filepath.Join(tmpDir, "evil"), "no file may be written outside project dirs")
}

func TestService_PromoteToDocument_RejectsTraversalProjects(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)
	ctx := context.Background()

	_, err := svc.AppendEntryToDate(ctx, AppendEntryRequestWithDate{
		ProjectAlias: "@personal",
		Content:      "note",
		Date:         "2026-01-02",
	})
	require.NoError(t, err)

	_, err = svc.PromoteToDocument(ctx, PromoteRequest{
		SourceProject: "@personal",
		Date:          "2026-01-02",
		TargetProject: `..\..\evil`,
		Title:         "Evil",
	})
	require.Error(t, err, "traversal target project must be rejected")
	assert.NoDirExists(t, filepath.Join(tmpDir, "evil"))
}