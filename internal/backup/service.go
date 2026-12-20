// Package backup provides automatic backup functionality for YANTA data.
// It creates timestamped backups of the vault and database before sync operations
// and manages backup retention according to configured limits.
package backup

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"yanta/internal/config"
	"yanta/internal/logger"
	"yanta/internal/paths"
)

type Service struct {
	onRestoreStaged func()
}

func NewService() *Service {
	return &Service{}
}

// SetRestoreStagedHandler sets what Restore runs once a restore is staged,
// normally an app restart so ApplyPendingRestore can swap it in.
func (s *Service) SetRestoreStagedHandler(handler func()) {
	s.onRestoreStaged = handler
}

// CreateBackup creates a timestamped backup of the data directory
func (s *Service) CreateBackup(dataDir string) error {
	if strings.TrimSpace(dataDir) == "" {
		return fmt.Errorf("data directory path is empty")
	}

	// Validate data directory exists
	info, err := os.Stat(dataDir)
	if os.IsNotExist(err) {
		return fmt.Errorf("data directory does not exist: %s", dataDir)
	}
	if err != nil {
		return fmt.Errorf("cannot access data directory %q: %w", dataDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("data directory path is not a directory: %s", dataDir)
	}

	// Create backups directory if it doesn't exist
	backupsPath := paths.GetBackupsPath()
	if err := os.MkdirAll(backupsPath, 0755); err != nil {
		return fmt.Errorf("failed to create backups directory: %w", err)
	}

	// Create timestamped backup directory. Directory names must stay parseable
	// by ListBackups, so a same-second collision waits for the next free
	// second instead of appending a suffix.
	backupPath, err := allocateUniqueBackupDir(filepath.Join(backupsPath, time.Now().Format("2006-01-02_15-04-05")))
	if err != nil {
		return err
	}

	if err := os.MkdirAll(backupPath, 0755); err != nil {
		return fmt.Errorf("failed to create backup directory: %w", err)
	}

	logger.WithFields(map[string]any{
		"dataDir":    dataDir,
		"backupPath": backupPath,
	}).Info("creating backup")

	// Copy vault directory
	vaultSrc := paths.GetVaultPath()
	vaultDest := filepath.Join(backupPath, "vault")
	if err := copyDir(vaultSrc, vaultDest); err != nil {
		// Cleanup failed backup
		os.RemoveAll(backupPath)
		return fmt.Errorf("failed to copy vault directory: %w", err)
	}

	dbSrc := paths.GetDatabasePath()
	dbDest := filepath.Join(backupPath, "yanta.db")
	if err := snapshotDatabase(dbSrc, dbDest); err != nil {
		os.RemoveAll(backupPath)
		return fmt.Errorf("failed to snapshot database: %w", err)
	}

	logger.WithField("backupPath", backupPath).Info("backup created successfully")

	return nil
}

// snapshotDatabase writes a consistent copy of the SQLite database at src to
// dst with VACUUM INTO, so frames still in the live WAL are included.
func snapshotDatabase(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	conn, err := sql.Open("sqlite", src)
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer conn.Close()

	if _, err := conn.Exec("VACUUM INTO ?", dst); err != nil {
		return fmt.Errorf("vacuum into %s: %w", dst, err)
	}
	return nil
}

// allocateUniqueBackupDir returns path, or a path one second later when it is
// already taken, so rapid backups never merge into one directory.
func allocateUniqueBackupDir(path string) (string, error) {
	for i := 0; i < 5; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", fmt.Errorf("checking backup directory: %w", err)
		}

		next := time.Now().Truncate(time.Second).Add(time.Second)
		if d := time.Until(next); d > 0 {
			time.Sleep(d)
		}
		path = filepath.Join(filepath.Dir(path), time.Now().Format("2006-01-02_15-04-05"))
	}
	return "", fmt.Errorf("no free backup timestamp within 5 seconds")
}

// ListBackups returns a list of available backups, sorted by timestamp (newest first)
func (s *Service) ListBackups(dataDir string) ([]BackupInfo, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, fmt.Errorf("data directory path is empty")
	}

	backups, err := listBackupDirs()
	if err != nil {
		return nil, err
	}

	for i := range backups {
		size, err := calculateDirSize(backups[i].Path)
		if err != nil {
			logger.WithFields(map[string]any{
				"path":  backups[i].Path,
				"error": err.Error(),
			}).Warn("failed to calculate backup size")
			continue
		}
		backups[i].Size = size
	}

	return backups, nil
}

// listBackupDirs returns the timestamped backup directories, newest first,
// without computing their sizes.
func listBackupDirs() ([]BackupInfo, error) {
	backupsPath := paths.GetBackupsPath()

	if _, err := os.Stat(backupsPath); os.IsNotExist(err) {
		return []BackupInfo{}, nil
	}

	entries, err := os.ReadDir(backupsPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read backups directory: %w", err)
	}

	var backups []BackupInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		timestamp, err := time.Parse("2006-01-02_15-04-05", entry.Name())
		if err != nil {
			logger.WithFields(map[string]any{
				"dirName": entry.Name(),
				"error":   err.Error(),
			}).Warn("skipping directory with invalid timestamp format")
			continue
		}

		backups = append(backups, BackupInfo{
			Timestamp: timestamp,
			Path:      filepath.Join(backupsPath, entry.Name()),
		})
	}

	sort.Slice(backups, func(i, j int) bool {
		return backups[i].Timestamp.After(backups[j].Timestamp)
	})

	return backups, nil
}

// RestoreBackup snapshots the current data, then stages the backup in
// paths.GetRestoreStagingPath() for ApplyPendingRestore. Live files are not touched.
func (s *Service) RestoreBackup(dataDir, backupPath string) error {
	if strings.TrimSpace(dataDir) == "" {
		return fmt.Errorf("data directory path is empty")
	}

	if strings.TrimSpace(backupPath) == "" {
		return fmt.Errorf("backup path is empty")
	}

	backupPath, err := resolveBackupDir(backupPath)
	if err != nil {
		return err
	}

	info, err := os.Stat(backupPath)
	if os.IsNotExist(err) {
		return fmt.Errorf("backup does not exist: %s", backupPath)
	}
	if err != nil {
		return fmt.Errorf("cannot access backup path %q: %w", backupPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("backup path is not a directory: %s", backupPath)
	}

	// Validate backup contains required files
	vaultBackup := filepath.Join(backupPath, "vault")
	dbBackup := filepath.Join(backupPath, "yanta.db")

	if _, err := os.Stat(vaultBackup); os.IsNotExist(err) {
		return fmt.Errorf("backup is missing vault directory")
	}

	if _, err := os.Stat(dbBackup); os.IsNotExist(err) {
		return fmt.Errorf("backup is missing database file")
	}

	logger.WithFields(map[string]any{
		"dataDir":    dataDir,
		"backupPath": backupPath,
	}).Info("staging backup restore")

	if err := s.CreateBackup(dataDir); err != nil {
		return fmt.Errorf("pre-restore snapshot: %w", err)
	}

	staging := paths.GetRestoreStagingPath()
	partial := staging + ".partial"
	if err := os.RemoveAll(partial); err != nil {
		return fmt.Errorf("failed to clear partial restore staging: %w", err)
	}
	if err := copyDir(vaultBackup, filepath.Join(partial, "vault")); err != nil {
		os.RemoveAll(partial)
		return fmt.Errorf("failed to stage vault: %w", err)
	}
	if err := copyFile(dbBackup, filepath.Join(partial, "yanta.db")); err != nil {
		os.RemoveAll(partial)
		return fmt.Errorf("failed to stage database: %w", err)
	}
	if err := os.RemoveAll(staging); err != nil {
		os.RemoveAll(partial)
		return fmt.Errorf("failed to clear restore staging: %w", err)
	}
	if err := os.Rename(partial, staging); err != nil {
		os.RemoveAll(partial)
		return fmt.Errorf("failed to finalize restore staging: %w", err)
	}

	logger.WithField("backupPath", backupPath).Info("backup restore staged")

	return nil
}

// ApplyPendingRestore swaps a restore staged by RestoreBackup into place. It
// must run before the database is opened. Each step keys on what is still in
// staging, so an interrupted apply resumes on the next launch.
func ApplyPendingRestore() error {
	staging := paths.GetRestoreStagingPath()
	if _, err := os.Stat(staging); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return fmt.Errorf("checking restore staging: %w", err)
	}

	vaultPath := paths.GetVaultPath()
	previousVault := vaultPath + ".pre-restore"
	stagedVault := filepath.Join(staging, "vault")
	if _, err := os.Stat(stagedVault); err == nil {
		if _, err := os.Stat(vaultPath); err == nil {
			if err := os.RemoveAll(previousVault); err != nil {
				return fmt.Errorf("clearing previous vault: %w", err)
			}
			if err := os.Rename(vaultPath, previousVault); err != nil {
				return fmt.Errorf("moving current vault aside: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("checking vault: %w", err)
		}
		if err := os.Rename(stagedVault, vaultPath); err != nil {
			if rbErr := os.Rename(previousVault, vaultPath); rbErr != nil {
				return fmt.Errorf("swapping in restored vault: %w (rollback failed: %v)", err, rbErr)
			}
			return fmt.Errorf("swapping in restored vault: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking staged vault: %w", err)
	}

	stagedDB := filepath.Join(staging, "yanta.db")
	if _, err := os.Stat(stagedDB); err == nil {
		dbPath := paths.GetDatabasePath()
		for _, sidecar := range []string{dbPath + "-wal", dbPath + "-shm"} {
			if err := os.Remove(sidecar); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("removing %s: %w", sidecar, err)
			}
		}
		if err := os.Rename(stagedDB, dbPath); err != nil {
			return fmt.Errorf("swapping in restored database: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking staged database: %w", err)
	}

	if err := os.RemoveAll(previousVault); err != nil {
		return fmt.Errorf("removing previous vault: %w", err)
	}
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("removing restore staging: %w", err)
	}

	logger.Info("pending backup restore applied")

	return nil
}

// DeleteBackup deletes a specific backup
func (s *Service) DeleteBackup(backupPath string) error {
	if strings.TrimSpace(backupPath) == "" {
		return fmt.Errorf("backup path is empty")
	}

	backupPath, err := resolveBackupDir(backupPath)
	if err != nil {
		return err
	}

	info, err := os.Stat(backupPath)
	if os.IsNotExist(err) {
		return fmt.Errorf("backup does not exist: %s", backupPath)
	}
	if err != nil {
		return fmt.Errorf("cannot access backup path %q: %w", backupPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("backup path is not a directory: %s", backupPath)
	}

	logger.WithField("backupPath", backupPath).Info("deleting backup")

	if err := os.RemoveAll(backupPath); err != nil {
		return fmt.Errorf("failed to delete backup: %w", err)
	}

	logger.WithField("backupPath", backupPath).Info("backup deleted successfully")

	return nil
}

// resolveBackupDir returns the absolute backupPath, requiring it to be a direct
// child of the backups directory named with a backup timestamp.
func resolveBackupDir(backupPath string) (string, error) {
	abs, err := filepath.Abs(backupPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve backup path: %w", err)
	}
	absBackups, err := filepath.Abs(paths.GetBackupsPath())
	if err != nil {
		return "", fmt.Errorf("failed to resolve backups path: %w", err)
	}
	if filepath.Dir(abs) != absBackups {
		return "", fmt.Errorf("backup path is outside backups directory")
	}
	if _, err := time.Parse("2006-01-02_15-04-05", filepath.Base(abs)); err != nil {
		return "", fmt.Errorf("invalid backup name %q", filepath.Base(abs))
	}
	return abs, nil
}

// PruneOldBackups removes old backups keeping only maxBackups most recent ones
// A maxBackups of 0 keeps every backup.
func (s *Service) PruneOldBackups(dataDir string, maxBackups int) error {
	if strings.TrimSpace(dataDir) == "" {
		return fmt.Errorf("data directory path is empty")
	}
	if maxBackups < 0 {
		return fmt.Errorf("maxBackups must not be negative")
	}
	if maxBackups == 0 {
		return nil
	}

	backups, err := listBackupDirs()
	if err != nil {
		return fmt.Errorf("failed to list backups: %w", err)
	}

	// If we have more backups than allowed, delete the oldest ones
	if len(backups) > maxBackups {
		backupsToDelete := backups[maxBackups:]

		logger.WithFields(map[string]any{
			"totalBackups":   len(backups),
			"maxBackups":     maxBackups,
			"backupsToDelete": len(backupsToDelete),
		}).Info("pruning old backups")

		for _, backup := range backupsToDelete {
			if err := s.DeleteBackup(backup.Path); err != nil {
				logger.WithFields(map[string]any{
					"path":  backup.Path,
					"error": err.Error(),
				}).Warn("failed to delete old backup")
				// Continue deleting other backups even if one fails
				continue
			}
		}

		logger.WithField("deletedCount", len(backupsToDelete)).Info("old backups pruned successfully")
	}

	return nil
}

// Wails-compatible methods (exposed to frontend)

// GetBackups returns a list of available backups for the frontend
func (s *Service) GetBackups(ctx context.Context) ([]BackupInfo, error) {
	dataDir := config.GetDataDirectory()

	logger.WithField("dataDir", dataDir).Debug("listing backups for frontend")

	backups, err := s.ListBackups(dataDir)
	if err != nil {
		logger.WithError(err).Error("failed to list backups")
		return nil, fmt.Errorf("failed to list backups: %w", err)
	}

	return backups, nil
}

// Restore stages a specific backup and runs the restore-staged handler so the
// next launch applies it.
func (s *Service) Restore(ctx context.Context, backupPath string) error {
	if s.onRestoreStaged == nil {
		return fmt.Errorf("restore staged handler is not set")
	}

	dataDir := config.GetDataDirectory()

	logger.WithFields(map[string]any{
		"dataDir":    dataDir,
		"backupPath": backupPath,
	}).Info("restoring backup from frontend")

	if err := s.RestoreBackup(dataDir, backupPath); err != nil {
		logger.WithError(err).Error("failed to restore backup")
		return fmt.Errorf("failed to restore backup: %w", err)
	}

	s.onRestoreStaged()
	return nil
}

// Delete deletes a specific backup
func (s *Service) Delete(ctx context.Context, backupPath string) error {
	logger.WithField("backupPath", backupPath).Info("deleting backup from frontend")

	if err := s.DeleteBackup(backupPath); err != nil {
		logger.WithError(err).Error("failed to delete backup")
		return fmt.Errorf("failed to delete backup: %w", err)
	}

	return nil
}

// GetConfig returns the current backup configuration
func (s *Service) GetConfig(ctx context.Context) (config.BackupConfig, error) {
	logger.Debug("getting backup configuration")

	cfg := config.GetBackupConfig()

	return cfg, nil
}

// SetConfig updates the backup configuration
func (s *Service) SetConfig(ctx context.Context, cfg config.BackupConfig) error {
	logger.WithFields(map[string]any{
		"enabled":    cfg.Enabled,
		"maxBackups": cfg.MaxBackups,
	}).Info("updating backup configuration from frontend")

	if err := config.SetBackupConfig(cfg); err != nil {
		logger.WithError(err).Error("failed to set backup configuration")
		return fmt.Errorf("failed to set backup configuration: %w", err)
	}

	return nil
}

// copyFile copies a single file from src to dst with optimized buffering
func copyFile(src, dst string) error {
	sourceFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer sourceFile.Close()

	sourceInfo, err := sourceFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat source file: %w", err)
	}

	destFile, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer destFile.Close()

	// Use larger buffer (64KB) for better I/O throughput
	buffer := make([]byte, 64*1024)
	if _, err := io.CopyBuffer(destFile, sourceFile, buffer); err != nil {
		return fmt.Errorf("failed to copy file contents: %w", err)
	}

	// Sync to ensure data is written to disk
	if err := destFile.Sync(); err != nil {
		return fmt.Errorf("failed to sync destination file: %w", err)
	}

	// Copy file permissions
	if err := os.Chmod(dst, sourceInfo.Mode()); err != nil {
		return fmt.Errorf("failed to set file permissions: %w", err)
	}

	return nil
}

// copyDir recursively copies a directory from src to dst with concurrent file copying
func copyDir(src, dst string) error {
	// Validate source directory exists
	sourceInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to stat source directory: %w", err)
	}
	if !sourceInfo.IsDir() {
		return fmt.Errorf("source is not a directory: %s", src)
	}

	// First pass: create all directories (sequential - must complete first)
	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("failed to get relative path: %w", err)
		}
		dstPath := filepath.Join(dst, relPath)

		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symlink: %s", path)
		}
		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Second pass: copy all files concurrently
	const maxWorkers = 8
	semaphore := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	var copyErr error
	var errMu sync.Mutex

	err = filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories (already created)
		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(src, path)
		if err != nil {
			return fmt.Errorf("failed to get relative path: %w", err)
		}
		dstPath := filepath.Join(dst, relPath)

		// Launch worker to copy this file
		wg.Add(1)
		semaphore <- struct{}{} // Acquire worker slot

		go func(srcPath, dstPath string, mode os.FileMode) {
			defer wg.Done()
			defer func() { <-semaphore }() // Release worker slot

			if err := copyFile(srcPath, dstPath); err != nil {
				errMu.Lock()
				if copyErr == nil {
					copyErr = fmt.Errorf("failed to copy %s: %w", srcPath, err)
				}
				errMu.Unlock()
			}
		}(path, dstPath, info.Mode())

		return nil
	})

	wg.Wait() // Wait for all workers to complete

	if err != nil {
		return err
	}
	if copyErr != nil {
		return copyErr
	}

	return nil
}

// calculateDirSize calculates the total size of a directory
func calculateDirSize(path string) (int64, error) {
	var size int64

	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})

	return size, err
}
