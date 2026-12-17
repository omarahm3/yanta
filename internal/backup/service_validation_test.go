package backup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"yanta/internal/logger"
	"yanta/internal/paths"
)

func TestDeleteBackup_RejectsSiblingDirectory(t *testing.T) {
	service := NewService()
	setupTestDataDir(t)
	t.Cleanup(func() { logger.Close() })

	backupsPath := paths.GetBackupsPath()
	require.NoError(t, os.MkdirAll(backupsPath, 0755))

	// Sibling whose name merely starts with the backups dir name.
	sibling := backupsPath + "_evil"
	require.NoError(t, os.MkdirAll(filepath.Join(sibling, "nested"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(sibling, "nested", "keep.txt"), []byte("x"), 0644))

	err := service.DeleteBackup(sibling)
	require.Error(t, err, "sibling directory must not be deletable as a backup")
	assert.DirExists(t, filepath.Join(sibling, "nested"), "sibling must survive a rejected delete")
}

func TestDeleteBackup_RejectsBackupsRootItself(t *testing.T) {
	service := NewService()
	setupTestDataDir(t)
	t.Cleanup(func() { logger.Close() })

	backupsPath := paths.GetBackupsPath()
	require.NoError(t, os.MkdirAll(backupsPath, 0755))

	err := service.DeleteBackup(backupsPath)
	require.Error(t, err, "the backups root itself must not be deletable")
	assert.DirExists(t, backupsPath)
}

func TestCreateBackup_ConsecutiveBackupsDoNotCollide(t *testing.T) {
	service := NewService()
	dataDir := setupTestDataDir(t)
	t.Cleanup(func() { logger.Close() })

	require.NoError(t, service.CreateBackup(dataDir))
	require.NoError(t, service.CreateBackup(dataDir))

	entries, err := os.ReadDir(paths.GetBackupsPath())
	require.NoError(t, err)

	var dirs int
	for _, e := range entries {
		if e.IsDir() {
			dirs++
		}
	}
	assert.Equal(t, 2, dirs, "two rapid backups must land in distinct directories")

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(paths.GetBackupsPath(), e.Name())
		assert.FileExists(t, filepath.Join(p, "vault", "test-file.txt"))
		assert.FileExists(t, filepath.Join(p, "yanta.db"))
	}
}