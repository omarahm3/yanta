package git

import (
	"sync"
	"testing"
)

func TestSyncManager_StartShutdown_NoRace(t *testing.T) {
	tempDir := t.TempDir()
	database := setupTestDB(t, tempDir)

	for i := 0; i < 10; i++ {
		sm := NewSyncManager(database)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); sm.Start() }()
		go func() { defer wg.Done(); sm.Shutdown() }()
		wg.Wait()
	}
}