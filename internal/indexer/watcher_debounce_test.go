package indexer

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"yanta/internal/document"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type concurrencyIndexer struct {
	*mockIndexer
	current atomic.Int32
	max     atomic.Int32
}

func (c *concurrencyIndexer) IndexDocument(ctx context.Context, path string) error {
	n := c.current.Add(1)
	for {
		m := c.max.Load()
		if n <= m || c.max.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(2 * time.Millisecond)
	c.current.Add(-1)
	return c.mockIndexer.IndexDocument(ctx, path)
}

func TestWatcher_ScheduleIndexing_WriteThenChmodStillIndexes(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}
	w, err := NewWatcher(v, mockIdx, WithDebounceWindow(20*time.Millisecond))
	require.NoError(t, err)

	written := createDocumentInVault(t, v, "@proj", "Written")
	w.scheduleIndexing(written, fsnotify.Write)
	w.scheduleIndexing(written, fsnotify.Chmod)
	time.Sleep(100 * time.Millisecond)

	mockIdx.mu.Lock()
	assert.Equal(t, []string{written}, mockIdx.indexed)
	mockIdx.indexed = nil
	mockIdx.mu.Unlock()

	touched := createDocumentInVault(t, v, "@proj", "Touched")
	w.scheduleIndexing(touched, fsnotify.Chmod)
	time.Sleep(100 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()
	assert.Empty(t, mockIdx.indexed, "a Chmod-only change must not be indexed")
}

func TestWatcher_Flush_IndexesBatchSequentially(t *testing.T) {
	v := createTestVault(t)
	idx := &concurrencyIndexer{mockIndexer: &mockIndexer{}}
	w, err := NewWatcher(v, idx, WithDebounceWindow(20*time.Millisecond))
	require.NoError(t, err)

	writer := document.NewFileWriter(v)
	for i := 0; i < 30; i++ {
		p := fmt.Sprintf("projects/@proj/doc-proj-%02d.json", i)
		require.NoError(t, writer.WriteFile(p, document.NewDocumentFile("@proj", fmt.Sprintf("Doc%d", i), nil)))
		w.scheduleIndexing(p, fsnotify.Write)
	}
	time.Sleep(time.Second)

	idx.mu.Lock()
	defer idx.mu.Unlock()
	assert.Len(t, idx.indexed, 30)
	assert.Equal(t, int32(1), idx.max.Load(), "watcher must index a batch sequentially")
}
