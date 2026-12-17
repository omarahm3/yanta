package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullWithStash_FailedPull_RestoresStashedChanges(t *testing.T) {
	skipIfNoGit(t)
	ctx := context.Background()
	service := NewService()

	remoteDir := t.TempDir()
	require.NoError(t, exec.CommandContext(ctx, "git", "init", "--bare", remoteDir).Run())

	cloneA := t.TempDir()
	require.NoError(t, service.Init(ctx, cloneA))
	require.NoError(t, runGit(ctx, cloneA, "config", "user.email", "a@example.com"))
	require.NoError(t, runGit(ctx, cloneA, "config", "user.name", "A"))
	require.NoError(t, service.SetRemote(ctx, cloneA, "origin", remoteDir))
	require.NoError(t, os.WriteFile(filepath.Join(cloneA, "shared.txt"), []byte("base"), 0o644))
	require.NoError(t, service.AddAll(ctx, cloneA))
	require.NoError(t, service.Commit(ctx, cloneA, "base"))
	branch, err := service.GetCurrentBranch(ctx, cloneA)
	require.NoError(t, err)
	require.NoError(t, service.Push(ctx, cloneA, "origin", branch))

	cloneB := t.TempDir()
	require.NoError(t, runGit(ctx, "", "clone", remoteDir, cloneB))
	require.NoError(t, runGit(ctx, cloneB, "config", "user.email", "b@example.com"))
	require.NoError(t, runGit(ctx, cloneB, "config", "user.name", "B"))
	require.NoError(t, os.WriteFile(filepath.Join(cloneB, "shared.txt"), []byte("remote change"), 0o644))
	require.NoError(t, service.AddAll(ctx, cloneB))
	require.NoError(t, service.Commit(ctx, cloneB, "remote change"))
	require.NoError(t, service.Push(ctx, cloneB, "origin", branch))

	require.NoError(t, os.WriteFile(filepath.Join(cloneA, "shared.txt"), []byte("local committed"), 0o644))
	require.NoError(t, service.AddAll(ctx, cloneA))
	require.NoError(t, service.Commit(ctx, cloneA, "local commit"))
	require.NoError(t, os.WriteFile(filepath.Join(cloneA, "shared.txt"), []byte("local uncommitted"), 0o644))

	err = service.PullWithStash(ctx, cloneA, "origin", branch)
	require.Error(t, err, "conflicting diverged pull must fail")

	// The stash must have been restored so the user's work survives the failed pull.
	restored, readErr := os.ReadFile(filepath.Join(cloneA, "shared.txt"))
	require.NoError(t, readErr)
	assert.Equal(t, "local uncommitted", string(restored), "uncommitted changes must be restored after failed pull")
}

// When both the pull and the stash pop fail, the user's changes stay trapped in
// the stash. The returned error must say so; logging a warning is not enough.
func TestComposePullStashError_MentionsStash(t *testing.T) {
	pullErr := errors.New("MERGE_CONFLICT: boom")
	popErr := errors.New("pop exploded")

	err := composePullStashError(pullErr, popErr)
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "stash")
	assert.Contains(t, err.Error(), "MERGE_CONFLICT")
	assert.Contains(t, err.Error(), "pop exploded")
}