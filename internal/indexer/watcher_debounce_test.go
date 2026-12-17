package indexer

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type blockingIndexer struct {
	*mockIndexer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingIndexer) IndexDocument(ctx context.Context, path string) error {
	b.entered <- struct{}{}
	<-b.release
	return nil
}

func TestWatcher_ScheduleIndexing_StaleTimerKeepsNewerTimer(t *testing.T) {
	v := createTestVault(t)
	idx := &blockingIndexer{
		mockIndexer: &mockIndexer{},
		entered:     make(chan struct{}, 4),
		release:     make(chan struct{}),
	}
	w, err := NewWatcher(v, idx, WithDebounceWindow(10*time.Millisecond))
	require.NoError(t, err)

	relPath := "projects/@proj/doc-stale.json"

	w.scheduleIndexing(relPath, fsnotify.Write)
	<-idx.entered

	// While T1's callback is inside executeIndexing, a newer event installs T2.
	w.debounceWindow = 30 * time.Second
	w.scheduleIndexing(relPath, fsnotify.Write)
	close(idx.release)
	time.Sleep(50 * time.Millisecond)

	w.debounceMu.Lock()
	_, pending := w.debounce[relPath]
	w.debounceMu.Unlock()
	assert.True(t, pending, "stale timer callback must not delete a newer pending timer")

	w.debounceMu.Lock()
	if tm, ok := w.debounce[relPath]; ok {
		tm.Stop()
		delete(w.debounce, relPath)
	}
	w.debounceMu.Unlock()
}