package git

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"yanta/internal/config"
	"yanta/internal/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupTestConfig sets up a test config and returns a cleanup function
func setupTestConfig(t *testing.T, tempDir string, gitCfg config.GitSyncConfig) func() {
	t.Helper()

	// Save current config
	originalDataDir := config.GetDataDirectory()
	originalGitCfg := config.GetGitSyncConfig()

	// Setup test config
	config.ResetForTesting()
	require.NoError(t, config.Init())
	require.NoError(t, config.SetDataDirectory(tempDir))
	require.NoError(t, config.SetGitSyncConfig(gitCfg))

	// Return cleanup function
	return func() {
		config.ResetForTesting()
		require.NoError(t, config.Init())
		require.NoError(t, config.SetDataDirectory(originalDataDir))
		require.NoError(t, config.SetGitSyncConfig(originalGitCfg))
	}
}

// setupTestDB creates a test database with migrations
func setupTestDB(t *testing.T, tempDir string) *sql.DB {
	t.Helper()

	dbPath := filepath.Join(tempDir, "test.db")
	database, err := db.OpenDB(dbPath)
	require.NoError(t, err)
	require.NoError(t, db.RunMigrations(database))

	t.Cleanup(func() {
		db.CloseDB(database)
	})

	return database
}

func TestSyncManager_NotifyChange_AccumulatesReasons(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		AutoPush:       false,
		CommitInterval: 10, // 10 minutes - won't trigger during test
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	// NotifyChange should accumulate reasons
	sm.NotifyChange("change 1")
	sm.NotifyChange("change 2")
	sm.NotifyChange("change 3")

	assert.Equal(t, 3, sm.GetPendingChangesCount())
	assert.True(t, sm.HasPendingChanges())
}

func TestSyncManager_DisabledSync_IgnoresChanges(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:    false,
		AutoCommit: false,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	sm.NotifyChange("test change")

	assert.Equal(t, 0, sm.GetPendingChangesCount())
	assert.False(t, sm.HasPendingChanges())
}

func TestSyncManager_AutoCommitDisabled_IgnoresChanges(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:    true,
		AutoCommit: false, // Auto-commit disabled
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	sm.NotifyChange("test change")

	assert.Equal(t, 0, sm.GetPendingChangesCount())
	assert.False(t, sm.HasPendingChanges())
}

func TestSyncManager_Shutdown_DoesNotFlush(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10, // 10 minutes
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create a file to change
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	sm := NewSyncManager(database)
	sm.Start()

	sm.NotifyChange("test change")
	assert.True(t, sm.HasPendingChanges())

	// Shutdown should NOT flush pending changes
	sm.Shutdown()

	// Verify no commit was made
	log, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.NotContains(t, log, "auto: test change")
}

func TestSyncManager_ShutdownAfterClose_IsIdempotent(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	sm.Shutdown()
	sm.Shutdown() // Should not panic

	// NotifyChange after shutdown should be ignored
	sm.NotifyChange("after shutdown")
	assert.Equal(t, 0, sm.GetPendingChangesCount())
}

func TestSyncManager_ManualOnlyMode(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 0, // 0 means manual only
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	sm.NotifyChange("test change")

	// With CommitInterval=0, changes should still be recorded
	assert.True(t, sm.HasPendingChanges())

	// But checkAndSync should not commit (manual only mode)
	sm.checkAndSync()
	// The pending changes remain
	assert.True(t, sm.HasPendingChanges())
}

func TestSyncManager_PersistsLastCommitTime(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create a file to change
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	// First sync manager
	sm1 := NewSyncManager(database)
	sm1.Start()

	sm1.NotifyChange("test change")

	// Manually trigger sync by calling performSync
	sm1.mu.Lock()
	reasons := sm1.reasons
	sm1.mu.Unlock()
	sm1.performSync(context.Background(), reasons)

	sm1.Shutdown()

	// Second sync manager should load the persisted time
	sm2 := NewSyncManager(database)
	defer sm2.Shutdown()

	// The lastCommitTime should be loaded from DB
	sm2.mu.Lock()
	lastCommitTime := sm2.lastCommitTime
	sm2.mu.Unlock()

	assert.False(t, lastCommitTime.IsZero(), "lastCommitTime should be loaded from DB")
}

func TestSyncManager_BuildCommitMessage(t *testing.T) {
	sm := &SyncManager{}

	t.Run("single reason", func(t *testing.T) {
		msg := sm.buildCommitMessage([]string{"indexed doc.json"})
		assert.Equal(t, "auto: indexed doc.json", msg)
	})

	t.Run("multiple reasons", func(t *testing.T) {
		msg := sm.buildCommitMessage([]string{"change 1", "change 2", "change 3"})
		assert.Equal(t, "auto: 3 changes", msg)
	})
}

func TestSyncManager_NotGitRepo_SkipsSync(t *testing.T) {
	tempDir := t.TempDir()
	// Don't initialize git repo

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	sm.NotifyChange("test change")
	assert.True(t, sm.HasPendingChanges())

	// performSync should handle non-git repo gracefully
	sm.mu.Lock()
	reasons := sm.reasons
	sm.mu.Unlock()
	sm.performSync(context.Background(), reasons)

	// Pending changes should still be there (sync didn't complete)
	// Actually, performSync won't clear them if it's not a git repo
}

func TestSyncManager_ForceSync(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 60, // 60 minutes - won't trigger naturally
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create a file to change
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	sm.NotifyChange("force sync test")
	assert.True(t, sm.HasPendingChanges())
	assert.Equal(t, 1, sm.GetPendingChangesCount())

	// ForceSync should commit immediately regardless of interval
	sm.ForceSync()

	// Pending changes should be cleared
	assert.False(t, sm.HasPendingChanges())
	assert.Equal(t, 0, sm.GetPendingChangesCount())

	// Verify commit was made
	log, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.Contains(t, log, "auto: force sync test")
}

func TestSyncManager_CheckAndSync_RespectsInterval(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10, // 10 minutes
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create a file to change
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	// Set lastCommitTime to now so interval hasn't passed
	sm.mu.Lock()
	sm.lastCommitTime = time.Now()
	sm.mu.Unlock()

	sm.NotifyChange("interval test")
	assert.True(t, sm.HasPendingChanges())

	// checkAndSync should NOT commit because interval hasn't passed
	sm.checkAndSync()

	// Pending changes should still be there
	assert.True(t, sm.HasPendingChanges())
	assert.Equal(t, 1, sm.GetPendingChangesCount())
}

func TestSyncManager_CheckAndSync_CommitsAfterInterval(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 1, // 1 minute
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create a file to change
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	// Set lastCommitTime to 2 minutes ago so interval has passed
	sm.mu.Lock()
	sm.lastCommitTime = time.Now().Add(-2 * time.Minute)
	sm.mu.Unlock()

	sm.NotifyChange("after interval test")
	assert.True(t, sm.HasPendingChanges())

	// checkAndSync SHOULD commit because interval has passed
	sm.checkAndSync()

	// Pending changes should be cleared
	assert.False(t, sm.HasPendingChanges())
	assert.Equal(t, 0, sm.GetPendingChangesCount())

	// Verify commit was made
	log, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.Contains(t, log, "auto: after interval test")
}

func TestSyncManager_NoPendingChanges_NoCommit(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 1,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	// Set lastCommitTime to 2 minutes ago
	sm.mu.Lock()
	sm.lastCommitTime = time.Now().Add(-2 * time.Minute)
	sm.mu.Unlock()

	// Don't call NotifyChange - no pending changes
	assert.False(t, sm.HasPendingChanges())

	// Get initial git log
	initialLog, err := getGitLog(tempDir)
	require.NoError(t, err)

	// checkAndSync should do nothing when no pending changes
	sm.checkAndSync()

	// Git log should be unchanged
	finalLog, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.Equal(t, initialLog, finalLog)
}

func TestSyncManager_CleanStatus_ClearsPending(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	// NotifyChange but don't actually create any file changes
	sm.NotifyChange("phantom change")
	assert.True(t, sm.HasPendingChanges())

	// ForceSync - git status will be clean, so pending should be cleared
	sm.ForceSync()

	// Pending should be cleared even though nothing was committed
	assert.False(t, sm.HasPendingChanges())
}

func TestSyncManager_MultipleChanges_BatchedCommit(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Create multiple files
	for i := 0; i < 5; i++ {
		testFile := filepath.Join(tempDir, "vault", "test"+string(rune('0'+i))+".txt")
		require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))
	}

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	// Multiple changes
	sm.NotifyChange("change 1")
	sm.NotifyChange("change 2")
	sm.NotifyChange("change 3")
	sm.NotifyChange("change 4")
	sm.NotifyChange("change 5")

	assert.Equal(t, 5, sm.GetPendingChangesCount())

	// Force sync should batch all changes
	sm.ForceSync()

	assert.False(t, sm.HasPendingChanges())

	// Verify commit message shows batch
	log, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.Contains(t, log, "auto: 5 changes")
}

func TestSyncManager_LoadsLastCommitTimeOnStartup(t *testing.T) {
	tempDir := t.TempDir()

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)

	// Manually insert a last commit time (store in UTC as the code does)
	expectedTime := time.Now().Add(-5 * time.Minute).Truncate(time.Second)
	_, err := database.Exec(
		"INSERT OR REPLACE INTO kv (key, value) VALUES (?, ?)",
		"last_auto_sync",
		expectedTime.UTC().Format(time.RFC3339),
	)
	require.NoError(t, err)

	// Create sync manager - should load the time
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	sm.mu.Lock()
	loadedTime := sm.lastCommitTime.Truncate(time.Second)
	sm.mu.Unlock()

	// Compare Unix timestamps to avoid timezone issues
	assert.Equal(t, expectedTime.Unix(), loadedTime.Unix())
}

func setupGitRepo(t *testing.T, repoPath string) {
	t.Helper()

	ctx := context.Background()
	gitService := NewService()
	require.NoError(t, gitService.Init(ctx, repoPath))

	cmd := exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = repoPath
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = repoPath
	require.NoError(t, cmd.Run())

	// Synced changes in these tests live under vault/ (the sync allowlist), so
	// ensure the directory exists.
	require.NoError(t, os.MkdirAll(filepath.Join(repoPath, "vault"), 0755))

	initialFile := filepath.Join(repoPath, "README.md")
	require.NoError(t, os.WriteFile(initialFile, []byte("# Test Repo"), 0644))

	require.NoError(t, gitService.AddAll(ctx, repoPath))
	require.NoError(t, gitService.Commit(ctx, repoPath, "initial commit"))
}

func TestSyncManager_BackupBeforeSync(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)

	// Setup config with both backup and sync enabled
	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()

	// Enable backup
	backupCfg := config.BackupConfig{
		Enabled:    true,
		MaxBackups: 10,
	}
	require.NoError(t, config.SetBackupConfig(backupCfg))

	// Create vault directory structure required by backup service
	vaultDir := filepath.Join(tempDir, "vault")
	require.NoError(t, os.MkdirAll(vaultDir, 0755))

	// Create a test file in vault
	testNote := filepath.Join(vaultDir, "note.md")
	require.NoError(t, os.WriteFile(testNote, []byte("# Test Note"), 0644))

	// Create database at the correct path that backup service expects
	dbPath := filepath.Join(tempDir, "yanta.db")
	database, err := db.OpenDB(dbPath)
	require.NoError(t, err)
	require.NoError(t, db.RunMigrations(database))

	t.Cleanup(func() {
		db.CloseDB(database)
	})

	// Create a file to change in the repo
	testFile := filepath.Join(tempDir, "vault", "test.txt")
	require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

	sm := NewSyncManager(database)
	sm.Start()
	defer sm.Shutdown()

	sm.NotifyChange("backup test")
	assert.True(t, sm.HasPendingChanges())

	// Get backups directory path
	backupsDir := filepath.Join(tempDir, ".backups")

	// Force sync - should create backup first
	sm.ForceSync()

	// Verify backup was created
	if _, err := os.Stat(backupsDir); os.IsNotExist(err) {
		t.Error("backups directory was not created")
	} else {
		// List backups
		entries, err := os.ReadDir(backupsDir)
		require.NoError(t, err)

		// Filter directories only
		var backupDirs []os.DirEntry
		for _, entry := range entries {
			if entry.IsDir() {
				backupDirs = append(backupDirs, entry)
			}
		}

		assert.GreaterOrEqual(t, len(backupDirs), 1, "at least one backup should be created")

		// Verify backup contains expected files
		if len(backupDirs) > 0 {
			firstBackup := filepath.Join(backupsDir, backupDirs[0].Name())
			backupVault := filepath.Join(firstBackup, "vault")
			backupDB := filepath.Join(firstBackup, "yanta.db")

			_, vaultErr := os.Stat(backupVault)
			_, dbErr := os.Stat(backupDB)

			assert.NoError(t, vaultErr, "backup should contain vault directory")
			assert.NoError(t, dbErr, "backup should contain yanta.db")
		}
	}

	// Verify sync still happened after backup
	assert.False(t, sm.HasPendingChanges())

	// Verify commit was made
	log, err := getGitLog(tempDir)
	require.NoError(t, err)
	assert.Contains(t, log, "auto: backup test")
}

// recordingEmitter is a toastEmitter test double that captures emissions.
// Notify is driven synchronously in these tests, so no locking is needed.
type recordingEmitter struct {
	toasts []map[string]any
}

func (r *recordingEmitter) EmitToast(kind, message string, durationMs int) {
	r.toasts = append(r.toasts, map[string]any{
		"type":     kind,
		"message":  message,
		"duration": durationMs,
	})
}

// A healthy repo commits/syncs on every interval; it must never spam a toast.
func TestSyncManager_Notify_HealthyNeverToasts(t *testing.T) {
	rec := &recordingEmitter{}
	sm := &SyncManager{}
	sm.SetEmitter(rec)

	sm.notify(&SyncResult{Status: SyncStatusSynced})
	sm.notify(&SyncResult{Status: SyncStatusCommitted})
	sm.notify(&SyncResult{Status: SyncStatusNoChanges})
	sm.notify(&SyncResult{Status: SyncStatusUpToDate})

	assert.Empty(t, rec.toasts, "healthy outcomes must not produce toasts")
}

// A failure is reported once; while it persists across ticks it stays quiet
// (no 60s spam). A change in failure kind produces a fresh toast.
func TestSyncManager_Notify_FailureToastsOnceUntilStateChanges(t *testing.T) {
	rec := &recordingEmitter{}
	sm := &SyncManager{}
	sm.SetEmitter(rec)

	sm.notify(&SyncResult{Status: SyncStatusPushFailed})
	require.Len(t, rec.toasts, 1)
	assert.Equal(t, "warning", rec.toasts[0]["type"])

	// Same failure on subsequent intervals -> no additional toasts.
	sm.notify(&SyncResult{Status: SyncStatusPushFailed})
	sm.notify(&SyncResult{Status: SyncStatusPushFailed})
	assert.Len(t, rec.toasts, 1, "a persistent failure must not re-toast every interval")

	// Failure kind changes (push failure -> merge conflict) -> new toast.
	sm.notify(&SyncResult{Status: SyncStatusConflict})
	require.Len(t, rec.toasts, 2)
	assert.Equal(t, "error", rec.toasts[1]["type"])
}

// Recovering from a failure emits exactly one success toast, then stays quiet.
func TestSyncManager_Notify_RecoveryToastsOnce(t *testing.T) {
	rec := &recordingEmitter{}
	sm := &SyncManager{}
	sm.SetEmitter(rec)

	sm.notify(&SyncResult{Status: SyncStatusPushFailed})
	require.Len(t, rec.toasts, 1)

	sm.notify(&SyncResult{Status: SyncStatusSynced})
	require.Len(t, rec.toasts, 2)
	assert.Equal(t, "success", rec.toasts[1]["type"])

	sm.notify(&SyncResult{Status: SyncStatusSynced})
	sm.notify(&SyncResult{Status: SyncStatusNoChanges})
	assert.Len(t, rec.toasts, 2, "recovery must fire once, then stay quiet")
}

// A hard error (e.g. not a repo, commit failed) surfaces its own message.
func TestSyncManager_Notify_HardErrorSurfacesMessage(t *testing.T) {
	rec := &recordingEmitter{}
	sm := &SyncManager{}
	sm.SetEmitter(rec)

	sm.notify(&SyncResult{Status: SyncStatusError, Message: "not a git repository"})
	require.Len(t, rec.toasts, 1)
	assert.Equal(t, "error", rec.toasts[0]["type"])
	assert.Equal(t, "not a git repository", rec.toasts[0]["message"])
}

// A change in the hard-error message must re-notify (not be suppressed as the
// same "error" state) — e.g. "not a repo" then "commit failed".
func TestSyncManager_Notify_ErrorDedupByMessage(t *testing.T) {
	rec := &recordingEmitter{}
	sm := &SyncManager{}
	sm.SetEmitter(rec)

	sm.notify(&SyncResult{Status: SyncStatusError, Message: "not a git repository"})
	sm.notify(&SyncResult{Status: SyncStatusError, Message: "not a git repository"})
	require.Len(t, rec.toasts, 1, "same error must not re-toast")

	sm.notify(&SyncResult{Status: SyncStatusError, Message: "commit failed"})
	require.Len(t, rec.toasts, 2, "a changed error message must re-toast")
}

// With no emitter wired (the default, e.g. in tests) notify is a safe no-op.
func TestSyncManager_Notify_NilEmitterIsNoop(t *testing.T) {
	sm := &SyncManager{}
	assert.NotPanics(t, func() {
		sm.notify(&SyncResult{Status: SyncStatusPushFailed})
		sm.notify(&SyncResult{Status: SyncStatusSynced})
		sm.notify(nil)
	})
}

// pushWithRebaseRetry triggers the reindex callback after a successful
// rebase-pull (non-fast-forward push). The callback must fire with a fresh
// context, not the git-operation context.
func TestSyncManager_PushWithRebaseRetry_TriggersReindex(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	remoteDir := filepath.Join(tempDir, "remote.git")
	localDir := filepath.Join(tempDir, "local")

	ctx := context.Background()
	gitService := NewService()

	cmd := exec.Command("git", "init", "--bare", remoteDir)
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "clone", remoteDir, localDir)
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	require.NoError(t, os.MkdirAll(filepath.Join(localDir, "vault"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(localDir, "vault", "initial.txt"), []byte("initial"), 0644))
	require.NoError(t, gitService.Add(ctx, localDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, localDir, "initial commit"))
	require.NoError(t, gitService.Push(ctx, localDir, "origin", "master"))

	remoteWorkDir := filepath.Join(tempDir, "remote-work")
	cmd = exec.Command("git", "clone", remoteDir, remoteWorkDir)
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = remoteWorkDir
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = remoteWorkDir
	require.NoError(t, cmd.Run())
	require.NoError(t, os.WriteFile(filepath.Join(remoteWorkDir, "vault", "remote.txt"), []byte("remote change"), 0644))
	require.NoError(t, gitService.Add(ctx, remoteWorkDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, remoteWorkDir, "remote commit"))
	require.NoError(t, gitService.Push(ctx, remoteWorkDir, "origin", "master"))

	require.NoError(t, os.WriteFile(filepath.Join(localDir, "vault", "local.txt"), []byte("local change"), 0644))
	require.NoError(t, gitService.Add(ctx, localDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, localDir, "local commit"))

	cleanup := setupTestConfig(t, localDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		AutoPush:       true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	var reindexCalled int
	sm.SetReindexFunc(func(ctx context.Context, headBefore, headAfter string) {
		reindexCalled++
	})

	status := sm.pushWithRebaseRetry(ctx, localDir, "master")
	assert.Equal(t, SyncStatusSynced, status)
	assert.Equal(t, 1, reindexCalled, "reindex callback must fire exactly once after a successful rebase-pull")
}

// pushWithRebaseRetry does NOT trigger the reindex callback when the push
// succeeds on the first try (no pull needed).
func TestSyncManager_PushWithRebaseRetry_NoReindexOnCleanPush(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	remoteDir := filepath.Join(tempDir, "remote.git")
	localDir := filepath.Join(tempDir, "local")

	ctx := context.Background()
	gitService := NewService()

	cmd := exec.Command("git", "init", "--bare", remoteDir)
	require.NoError(t, cmd.Run())

	cmd = exec.Command("git", "clone", remoteDir, localDir)
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "config", "user.email", "test@example.com")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())
	cmd = exec.Command("git", "config", "user.name", "Test User")
	cmd.Dir = localDir
	require.NoError(t, cmd.Run())

	require.NoError(t, os.MkdirAll(filepath.Join(localDir, "vault"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(localDir, "vault", "initial.txt"), []byte("initial"), 0644))
	require.NoError(t, gitService.Add(ctx, localDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, localDir, "initial commit"))

	cleanup := setupTestConfig(t, localDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		AutoPush:       true,
		CommitInterval: 10,
	})
	defer cleanup()

	database := setupTestDB(t, tempDir)
	sm := NewSyncManager(database)
	defer sm.Shutdown()

	var reindexCalled int
	sm.SetReindexFunc(func(ctx context.Context, headBefore, headAfter string) {
		reindexCalled++
	})

	status := sm.pushWithRebaseRetry(ctx, localDir, "master")
	assert.Equal(t, SyncStatusSynced, status)
	assert.Equal(t, 0, reindexCalled, "reindex callback must NOT fire when no pull was needed")
}

func TestSyncManager_CleanTree_SkipsBackup(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	setupGitRepo(t, tempDir)
	writeRepoFile(t, tempDir, ".gitignore", "yanta.db*\n.backups/\n")
	writeRepoFile(t, tempDir, "vault/note.md", "# Test Note")
	ctx := context.Background()
	gitService := NewService()
	require.NoError(t, gitService.AddAll(ctx, tempDir))
	require.NoError(t, gitService.Commit(ctx, tempDir, "vault"))

	cleanup := setupTestConfig(t, tempDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		CommitInterval: 10,
	})
	defer cleanup()
	require.NoError(t, config.SetBackupConfig(config.BackupConfig{Enabled: true, MaxBackups: 10}))

	database, err := db.OpenDB(filepath.Join(tempDir, "yanta.db"))
	require.NoError(t, err)
	require.NoError(t, db.RunMigrations(database))
	t.Cleanup(func() { db.CloseDB(database) })

	sm := NewSyncManager(database)
	defer sm.Shutdown()

	sm.NotifyChange("phantom")
	sm.ForceSync()

	assert.NoDirExists(t, filepath.Join(tempDir, ".backups"), "a sync with nothing to commit must not back up")
	assert.False(t, sm.HasPendingChanges())
}

func TestSyncManager_PullOnly_IntegratesRemoteChanges(t *testing.T) {
	skipIfNoGit(t)

	tempDir := t.TempDir()
	remoteDir := filepath.Join(tempDir, "remote.git")
	localDir := filepath.Join(tempDir, "local")
	remoteWorkDir := filepath.Join(tempDir, "remote-work")
	ctx := context.Background()
	gitService := NewService()

	require.NoError(t, runGit(ctx, "", "init", "--bare", remoteDir))
	require.NoError(t, runGit(ctx, "", "clone", remoteDir, localDir))
	configureGitUser(t, localDir)
	writeRepoFile(t, localDir, "vault/initial.txt", "initial")
	require.NoError(t, gitService.Add(ctx, localDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, localDir, "initial commit"))
	require.NoError(t, gitService.Push(ctx, localDir, "origin", "master"))

	require.NoError(t, runGit(ctx, "", "clone", remoteDir, remoteWorkDir))
	configureGitUser(t, remoteWorkDir)
	writeRepoFile(t, remoteWorkDir, "vault/remote.txt", "remote change")
	require.NoError(t, gitService.Add(ctx, remoteWorkDir, "vault/"))
	require.NoError(t, gitService.Commit(ctx, remoteWorkDir, "remote commit"))
	require.NoError(t, gitService.Push(ctx, remoteWorkDir, "origin", "master"))

	cleanup := setupTestConfig(t, localDir, config.GitSyncConfig{
		Enabled:        true,
		AutoCommit:     true,
		AutoPush:       true,
		CommitInterval: 10,
	})
	defer cleanup()

	sm := NewSyncManager(setupTestDB(t, tempDir))
	defer sm.Shutdown()

	var reindexCalled int
	sm.SetReindexFunc(func(ctx context.Context, headBefore, headAfter string) {
		reindexCalled++
	})

	result := sm.pullOnly(ctx)
	require.NotNil(t, result)
	assert.Equal(t, SyncStatusUpToDate, result.Status)
	assert.FileExists(t, filepath.Join(localDir, "vault", "remote.txt"))
	assert.Equal(t, 1, reindexCalled, "reindex must fire once after pulling remote changes")
}
