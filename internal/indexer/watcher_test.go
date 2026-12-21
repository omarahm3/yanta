package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"yanta/internal/document"
	"yanta/internal/vault"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockIndexer struct {
	indexed  []string
	removed  []string
	journals []string
	mu       sync.Mutex
}

func (m *mockIndexer) ReindexJournalDate(ctx context.Context, projectAlias, date string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.journals = append(m.journals, projectAlias+"/"+date)
	return nil
}

func (m *mockIndexer) IndexDocument(ctx context.Context, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.indexed = append(m.indexed, path)
	return nil
}

func (m *mockIndexer) RemoveDocument(ctx context.Context, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.removed = append(m.removed, path)
	return nil
}

func (m *mockIndexer) RemoveDocumentCompletely(ctx context.Context, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.removed = append(m.removed, path)
	return nil
}

func (m *mockIndexer) ClearIndex(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.indexed = nil
	m.removed = nil
	return nil
}

func createTestVault(t *testing.T) *vault.Vault {
	tempDir := t.TempDir()
	v, err := vault.New(vault.Config{RootPath: tempDir})
	require.NoError(t, err)
	return v
}

func createProjectDir(t *testing.T, v *vault.Vault, projectAlias string) {
	projectPath := v.ProjectPath(projectAlias)
	err := os.MkdirAll(projectPath, 0755)
	require.NoError(t, err)
}

func createDocumentInVault(t *testing.T, v *vault.Vault, projectAlias, title string) string {
	createProjectDir(t, v, projectAlias)

	docFile := document.NewDocumentFile(projectAlias, title, nil)
	writer := document.NewFileWriter(v)

	aliasSlug := strings.TrimPrefix(projectAlias, "@")
	filename := fmt.Sprintf("doc-%s-%d.json", aliasSlug, time.Now().UnixNano())
	relPath := filepath.Join("projects", projectAlias, filename)

	err := writer.WriteFile(relPath, docFile)
	require.NoError(t, err)

	// Return forward slashes for cross-platform consistency (matches vault.RelativePath behavior)
	return filepath.ToSlash(relPath)
}

func modifyDocument(t *testing.T, v *vault.Vault, relPath, newContent string) {
	reader := document.NewFileReader(v)
	docFile, err := reader.ReadFile(relPath)
	require.NoError(t, err)

	docFile.Meta.Title = newContent
	docFile.UpdateTimestamp()

	writer := document.NewFileWriter(v)
	err = writer.WriteFile(relPath, docFile)
	require.NoError(t, err)
}

func deleteDocument(t *testing.T, v *vault.Vault, relPath string) {
	fullPath, err := v.DocumentPath(relPath)
	require.NoError(t, err)

	err = os.Remove(fullPath)
	require.NoError(t, err)
}

func createFileInVault(t *testing.T, v *vault.Vault, projectAlias, filename, content string) {
	createProjectDir(t, v, projectAlias)

	fullPath := filepath.Join(v.ProjectPath(projectAlias), filename)
	dir := filepath.Dir(fullPath)

	err := os.MkdirAll(dir, 0755)
	require.NoError(t, err)

	err = os.WriteFile(fullPath, []byte(content), 0644)
	require.NoError(t, err)
}

func TestWatcher_CreateDocument(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@test-project", "Test Document")

	time.Sleep(1 * time.Second)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Contains(t, mockIdx.indexed, docPath, "document should be indexed")
}

func TestWatcher_DebounceRapidWrites(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	const window = time.Second
	watcher, err := NewWatcher(v, mockIdx, WithDebounceWindow(window))
	require.NoError(t, err)

	docPath := createDocumentInVault(t, v, "@test-project", "Test")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	start := time.Now()
	for i := 0; i < 10; i++ {
		modifyDocument(t, v, docPath, fmt.Sprintf("Content %d", i))
		time.Sleep(10 * time.Millisecond)
	}
	require.Less(t, time.Since(start), window, "burst must fit in one debounce window")

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		mockIdx.mu.Lock()
		defer mockIdx.mu.Unlock()
		assert.NotEmpty(c, mockIdx.indexed)
	}, 5*time.Second, 50*time.Millisecond)

	time.Sleep(window + 200*time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()
	assert.Equal(t, []string{docPath}, mockIdx.indexed, "rapid writes should be debounced to single index")
}

func TestWatcher_DeleteDocument(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@test-project", "Test Document")
	time.Sleep(600 * time.Millisecond)

	deleteDocument(t, v, docPath)
	time.Sleep(600 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Contains(t, mockIdx.removed, docPath, "document should be removed from index")
}

func TestWatcher_IgnoreNonDocumentFiles(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	createFileInVault(t, v, "@test-project", "README.md", "# Test Project")
	createFileInVault(t, v, "@test-project", "assets/image.png", "binary data")

	time.Sleep(600 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Empty(t, mockIdx.indexed, "non-document files should not be indexed")
}

func TestWatcher_WatchNewDirectories(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@new-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@new-project", "New Document")
	time.Sleep(600 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Contains(t, mockIdx.indexed, docPath, "document in new directory should be indexed")
}

func TestWatcher_GracefulShutdown(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	createDocumentInVault(t, v, "@test-project", "Test")
	time.Sleep(100 * time.Millisecond)

	err = watcher.Stop()
	assert.NoError(t, err, "shutdown should complete without errors")
}

func TestWatcher_MultipleDocuments(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	doc1 := createDocumentInVault(t, v, "@project-1", "Document 1")
	doc2 := createDocumentInVault(t, v, "@project-1", "Document 2")
	doc3 := createDocumentInVault(t, v, "@project-2", "Document 3")

	assert.EventuallyWithT(t, func(c *assert.CollectT) {
		mockIdx.mu.Lock()
		defer mockIdx.mu.Unlock()
		assert.Contains(c, mockIdx.indexed, doc1, "doc1 should be indexed")
		assert.Contains(c, mockIdx.indexed, doc2, "doc2 should be indexed")
		assert.Contains(c, mockIdx.indexed, doc3, "doc3 should be indexed")
	}, 5*time.Second, 50*time.Millisecond)
}

// documentContentHash computes the content hash of the document at relPath the
// same way the watcher and Save do, so a test can simulate what the app records
// via NoteAppWrite after writing a file.
func documentContentHash(t *testing.T, v *vault.Vault, relPath string) string {
	reader := document.NewFileReader(v)
	df, err := reader.ReadFile(relPath)
	require.NoError(t, err)
	return document.ComputeFileHash(df)
}

// A write the app has reconciled (via NoteAppWrite) must not be re-indexed or
// reported as an external change, regardless of debounce timing.
func TestWatcher_NoteAppWrite_SkipsSelfWrite(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx, WithDebounceWindow(100*time.Millisecond))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@test-project", "Test Document")
	time.Sleep(300 * time.Millisecond)

	// Clear the indexed list to track only the next write
	mockIdx.mu.Lock()
	mockIdx.indexed = nil
	mockIdx.mu.Unlock()

	// Simulate an app save: write the file, then record the resulting content
	// hash — exactly what Service.Save does after WriteFile.
	modifyDocument(t, v, docPath, "Modified Content")
	watcher.NoteAppWrite(docPath, documentContentHash(t, v, docPath))

	// Wait for the debounce window to elapse and the handler to run.
	time.Sleep(300 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	// The app's own write must not be re-indexed.
	assert.Empty(t, mockIdx.indexed, "reconciled self-write should not be re-indexed")
}

// A change on disk that the app has not reconciled is a genuine external change
// and must be indexed.
func TestWatcher_ExternalChange_Indexed(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx, WithDebounceWindow(100*time.Millisecond))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@test-project", "Test Document")
	time.Sleep(300 * time.Millisecond)

	// Clear state
	mockIdx.mu.Lock()
	mockIdx.indexed = nil
	mockIdx.mu.Unlock()

	// Modify the document without recording it — a genuine external change.
	modifyDocument(t, v, docPath, "External Edit")

	// Wait for the debounce window to pass
	time.Sleep(300 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Contains(t, mockIdx.indexed, docPath, "unreconciled external change should be indexed")
}

// A self-write reconciled once must not silently swallow a later genuine
// external change to the same path.
func TestWatcher_ExternalChange_AfterSelfWrite(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}

	watcher, err := NewWatcher(v, mockIdx, WithDebounceWindow(100*time.Millisecond))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = watcher.Start(ctx)
	require.NoError(t, err)
	defer watcher.Stop()

	createProjectDir(t, v, "@test-project")
	time.Sleep(200 * time.Millisecond)

	docPath := createDocumentInVault(t, v, "@test-project", "Test Document")
	time.Sleep(300 * time.Millisecond)

	// App save, reconciled.
	modifyDocument(t, v, docPath, "App Content")
	watcher.NoteAppWrite(docPath, documentContentHash(t, v, docPath))
	time.Sleep(300 * time.Millisecond)

	mockIdx.mu.Lock()
	mockIdx.indexed = nil
	mockIdx.mu.Unlock()

	// A later external edit with different content must still be indexed.
	modifyDocument(t, v, docPath, "External Content")
	time.Sleep(300 * time.Millisecond)

	mockIdx.mu.Lock()
	defer mockIdx.mu.Unlock()

	assert.Contains(t, mockIdx.indexed, docPath, "external change after a self-write should be indexed")
}

func TestWatcher_SkipsAssetsDirectories(t *testing.T) {
	v := createTestVault(t)
	createFileInVault(t, v, "@test-project", "assets/image.png", "binary data")

	watcher, err := NewWatcher(v, &mockIndexer{}, WithDebounceWindow(20*time.Millisecond))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	require.NoError(t, watcher.Start(ctx))
	defer watcher.Stop()

	require.NoError(t, os.MkdirAll(filepath.Join(v.ProjectPath("@new"), "assets"), 0755))
	time.Sleep(200 * time.Millisecond)

	watched := watcher.watcher.WatchList()
	assert.Contains(t, watched, v.ProjectPath("@test-project"))
	assert.Contains(t, watched, v.ProjectPath("@new"))
	for _, p := range watched {
		assert.NotEqual(t, "assets", filepath.Base(p), "assets directory %s must not be watched", p)
	}
}

func TestWatcher_ExecuteIndexing_RoutesJournalAndSkipsNonDocs(t *testing.T) {
	v := createTestVault(t)
	mockIdx := &mockIndexer{}
	w, err := NewWatcher(v, mockIdx)
	require.NoError(t, err)

	w.executeIndexing("projects/@p/journal/2026-12-20.json", fsnotify.Write)

	mockIdx.mu.Lock()
	assert.Equal(t, []string{"@p/2026-12-20"}, mockIdx.journals)
	assert.Empty(t, mockIdx.indexed)
	mockIdx.mu.Unlock()

	assert.False(t, isDocumentFile("projects/@p/.project.json"))
	assert.False(t, isDocumentFile("projects/@p/.tmp-doc-1.json"))
	assert.False(t, isDocumentFile("projects/@p/journal/2026-12-20.json"))
	assert.True(t, isDocumentFile("projects/@p/doc-x.json"))
	assert.True(t, isJournalFile("projects/@p/journal/2026-12-20.json"))
	assert.False(t, isJournalFile("projects/@p/journal/2026-12-20.json.tmp"))
	assert.False(t, isJournalFile("projects/@p/journal/notes.json"))

	docPath := createDocumentInVault(t, v, "@proj", "Doc")
	failing, err := NewWatcher(v, &failingIndexer{mockIndexer: &mockIndexer{}})
	require.NoError(t, err)
	failing.executeIndexing(docPath, fsnotify.Write)
	assert.False(t, failing.isReconciled(docPath, documentContentHash(t, v, docPath)),
		"a failed IndexDocument must not mark the file reconciled")
}
