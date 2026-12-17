package indexer

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/require"
	"yanta/internal/document"
)

type failingIndexer struct{ *mockIndexer }

func (f *failingIndexer) IndexDocument(ctx context.Context, path string) error {
	return context.DeadlineExceeded
}

func TestWatcher_ExecuteIndexing_DoesNotBlockWhenErrorsFull(t *testing.T) {
	v := createTestVault(t)
	writer := document.NewFileWriter(v)
	paths := make([]string, 15)
	for i := range paths {
		paths[i] = fmt.Sprintf("projects/@proj/doc-proj-%02d.json", i)
		require.NoError(t, writer.WriteFile(paths[i], document.NewDocumentFile("@proj", fmt.Sprintf("Doc%d", i), nil)))
	}

	w, err := NewWatcher(v, &failingIndexer{mockIndexer: &mockIndexer{}})
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		for _, relPath := range paths {
			w.executeIndexing(relPath, fsnotify.Write)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("executeIndexing blocked: errors channel fills and is never drained in production")
	}

	count := 0
	for len(w.errors) > 0 {
		<-w.errors
		count++
	}
	require.Equal(t, 10, count, "expected the errors buffer to fill with index failures")
}
