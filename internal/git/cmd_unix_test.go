//go:build !windows

package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHideConsoleWindow_Unix(t *testing.T) {
	t.Run("is a no-op on Unix systems", func(t *testing.T) {
		cmd := exec.Command("git", "--version")

		// SysProcAttr should be nil initially
		if cmd.SysProcAttr != nil {
			t.Log("SysProcAttr is not nil initially, but that's OK")
		}

		// Call the function
		hideConsoleWindow(cmd)

		// On Unix, this should be a no-op
		// We can't check specific Windows fields, but we can verify
		// the command still works
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("command failed: %v", err)
		}

		if len(output) == 0 {
			t.Error("expected output from git --version")
		}
	})

	t.Run("does not break existing attributes", func(t *testing.T) {
		cmd := exec.Command("git", "--version")

		// Call the function - should not panic or cause issues
		hideConsoleWindow(cmd)

		// Command should still be executable
		if err := cmd.Run(); err != nil {
			t.Fatalf("command should run successfully: %v", err)
		}
	})

	t.Run("Unix systems don't show console windows", func(t *testing.T) {
		// This is a documentation test
		t.Log("Unix systems (Linux, macOS) don't show console windows for subprocesses")
		t.Log("hideConsoleWindow is a no-op on these platforms")
		t.Log("The function exists for cross-platform compatibility")
	})
}

func TestCheckInstalled_BrokenGitStub(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
	t.Setenv("PATH", dir)

	installed, err := NewService().CheckInstalled()
	require.NoError(t, err)
	assert.False(t, installed, "a git that cannot run must report not installed")
}

func TestPullRebaseAbortsWhenKilledMidRebase(t *testing.T) {
	skipIfNoGit(t)
	ctx := context.Background()
	service := NewService()

	remoteDir := t.TempDir()
	require.NoError(t, runGit(ctx, "", "init", "--bare", remoteDir))

	cloneA := t.TempDir()
	require.NoError(t, service.Init(ctx, cloneA))
	configureGitUser(t, cloneA)
	require.NoError(t, service.SetRemote(ctx, cloneA, "origin", remoteDir))
	writeRepoFile(t, cloneA, "vault/a.json", "{}")
	require.NoError(t, service.AddAll(ctx, cloneA))
	require.NoError(t, service.Commit(ctx, cloneA, "first"))
	branch, err := service.GetCurrentBranch(ctx, cloneA)
	require.NoError(t, err)
	require.NoError(t, runGit(ctx, cloneA, "push", "-u", "origin", branch))

	cloneB := t.TempDir()
	require.NoError(t, runGit(ctx, "", "clone", remoteDir, cloneB))
	configureGitUser(t, cloneB)
	writeRepoFile(t, cloneB, "vault/b.json", "{}")
	require.NoError(t, service.AddAll(ctx, cloneB))
	require.NoError(t, service.Commit(ctx, cloneB, "from B"))
	require.NoError(t, service.Push(ctx, cloneB, "origin", branch))

	writeRepoFile(t, cloneA, "vault/a2.json", "{}")
	require.NoError(t, service.AddAll(ctx, cloneA))
	require.NoError(t, service.Commit(ctx, cloneA, "local on A"))

	// The hook's parent is the `git rebase` that `git pull` spawned; killing it
	// leaves .git/rebase-merge behind exactly like a killed pull.
	writeRepoFile(t, cloneA, ".git/hooks/post-checkout", "#!/bin/sh\nkill -9 $PPID\n")
	require.NoError(t, os.Chmod(filepath.Join(cloneA, ".git", "hooks", "post-checkout"), 0o755))

	require.Error(t, service.PullRebase(ctx, cloneA, "origin", branch))

	assert.Equal(t, "", service.InProgressOperation(cloneA), "repo must not be left mid-rebase")
	current, err := service.GetCurrentBranch(ctx, cloneA)
	require.NoError(t, err)
	assert.Equal(t, branch, current, "HEAD must be back on the branch, not detached")
	log, err := getGitLog(cloneA)
	require.NoError(t, err)
	assert.Contains(t, log, "local on A")
}
