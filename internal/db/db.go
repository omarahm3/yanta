// Package db provides database connection management and utilities.
package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"yanta/internal/logger"
	"yanta/internal/paths"
)

var (
	ErrFailedToOpenDB       = errors.New("failed to open database")
	ErrFailedToApplyPragmas = errors.New("failed to apply pragmas")
	ErrCorrupt              = errors.New("database corruption detected")
)

func DefaultPath() string {
	return paths.GetDatabasePath()
}

func OpenDB(path string) (*sql.DB, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("%w: failed to create directory %s: %v", ErrFailedToOpenDB, dir, err)
	}

	dsn := path

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFailedToOpenDB, err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	// Don't apply WAL pragma for in-memory databases (causes schema visibility issues)
	useWAL := path != ":memory:"
	if err := ApplyPragmas(db, useWAL); err != nil {
		db.Close()
		return nil, fmt.Errorf("%w: %w", ErrFailedToApplyPragmas, err)
	}

	if useWAL {
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			if err := os.Chmod(p, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
				db.Close()
				return nil, fmt.Errorf("%w: restricting permissions on %s: %v", ErrFailedToOpenDB, p, err)
			}
		}
	}

	return db, nil
}

func CloseDB(db *sql.DB) error {
	if db == nil {
		return nil
	}

	_, _ = db.Exec("PRAGMA optimize")
	_, _ = db.Exec("PRAGMA wal_checkpoint(FULL)")

	return db.Close()
}

// IntegrityCheck runs PRAGMA quick_check, which catches page-level corruption
// without the full index cross-check of integrity_check, so it stays cheap
// enough to run on every startup.
func IntegrityCheck(db *sql.DB) error {
	var result string
	err := db.QueryRow("PRAGMA quick_check").Scan(&result)
	if err != nil {
		return fmt.Errorf("integrity check failed to run: %w", err)
	}

	if result != "ok" {
		return fmt.Errorf("%w: %s", ErrCorrupt, result)
	}

	logger.Debug("database integrity check passed")
	return nil
}

// OpenIndex opens, migrates and checks the index DB at path. The DB is a
// disposable index of the vault, so a corrupt file is moved aside (with its
// -wal/-shm) to <path>.corrupt-<timestamp> and a fresh DB is opened in its
// place for the vault scan to rebuild. It returns the quarantine path, or ""
// when the DB was healthy.
func OpenIndex(path string) (*sql.DB, string, error) {
	database, err := openMigrated(path)
	if err == nil {
		err = IntegrityCheck(database)
		if err != nil {
			database.Close()
		}
	}
	if err == nil {
		return database, "", nil
	}
	if !isCorrupt(err) {
		return nil, "", err
	}

	logger.Warnf("index database is corrupt, quarantining it: %v", err)
	dst := path + ".corrupt-" + time.Now().Format("20060102-150405")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(path+suffix, dst+suffix); err != nil && !os.IsNotExist(err) {
			return nil, "", fmt.Errorf("quarantining corrupt database: %w", err)
		}
	}

	database, err = openMigrated(path)
	if err != nil {
		return nil, "", err
	}
	return database, dst, nil
}

func openMigrated(path string) (*sql.DB, error) {
	database, err := OpenDB(path)
	if err != nil {
		return nil, err
	}
	if err := RunMigrations(database); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

func isCorrupt(err error) bool {
	if errors.Is(err, ErrCorrupt) {
		return true
	}
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}

// CleanupLockFiles removes SQLite lock and journal files.
//
// ⚠️  DANGER: This function deletes WAL files that may contain uncommitted data!
// Only call this in these specific scenarios:
//   - After successful CloseDB() (WAL already checkpointed)
//   - During corruption recovery when data loss is acceptable
//   - When absolutely certain the database is not in use
//
// DO NOT call this before opening the database - SQLite needs the WAL
// files to recover uncommitted changes from previous sessions.
func CleanupLockFiles(dbPath string) error {
	dir := filepath.Dir(dbPath)
	logger.Debugf("cleaning up lock files in %s", dir)
	baseName := strings.TrimSuffix(filepath.Base(dbPath), ".db")

	lockFiles := []string{
		baseName + ".db-wal",
		baseName + ".db-shm",
		baseName + ".db-journal",
		baseName + ".db-wal-shm",
	}

	for _, lockFile := range lockFiles {
		fullPath := filepath.Join(dir, lockFile)
		if _, err := os.Stat(fullPath); err == nil {
			logger.Warnf("removing lock file %s (may cause data loss if DB is active)", fullPath)
			os.Remove(fullPath)
		}
	}

	return nil
}

// ForceCleanup is an alias for CleanupLockFiles.
//
// ⚠️  EXTREME DANGER: This forcibly deletes database lock files.
// Only use this when recovering from database corruption and data loss is acceptable.
// NEVER call this during normal operation or before opening the database.
func ForceCleanup(dbPath string) error {
	logger.Warn("ForceCleanup called - this may cause data loss!")
	return CleanupLockFiles(dbPath)
}
