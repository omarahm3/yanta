package indexer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/journal"
	"yanta/internal/vault"

	"github.com/fsnotify/fsnotify"
)

type DocumentIndexer interface {
	IndexDocument(ctx context.Context, path string) error
	RemoveDocument(ctx context.Context, path string) error
	RemoveDocumentCompletely(ctx context.Context, path string) error
	ClearIndex(ctx context.Context) error
	ReindexJournalDate(ctx context.Context, projectAlias, date string) error
}

type Watcher struct {
	vault   *vault.Vault
	indexer DocumentIndexer
	watcher *fsnotify.Watcher

	pendingOps     map[string]fsnotify.Op
	flushTimer     *time.Timer
	debounceMu     sync.Mutex
	debounceWindow time.Duration
	flushMu        sync.Mutex

	eventBus *events.EventBus

	fileReader *document.FileReader

	// hashMu protects reconciledHashes. reconciledHashes[relPath] holds the
	// content hash of the last version the app has already reconciled (written
	// or indexed) for that path. A disk change whose hash matches is a self-write
	// and is ignored; anything else is a genuine external change.
	hashMu           sync.Mutex
	reconciledHashes map[string]string

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	errors chan error
}

type WatcherOption func(*Watcher)

func WithDebounceWindow(d time.Duration) WatcherOption {
	return func(w *Watcher) {
		w.debounceWindow = d
	}
}

func WithEventBus(bus *events.EventBus) WatcherOption {
	return func(w *Watcher) {
		w.eventBus = bus
	}
}

func NewWatcher(
	vault *vault.Vault,
	indexer DocumentIndexer,
	opts ...WatcherOption,
) (*Watcher, error) {
	fsWatcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("creating fsnotify watcher: %w", err)
	}

	w := &Watcher{
		vault:            vault,
		indexer:          indexer,
		watcher:          fsWatcher,
		fileReader:       document.NewFileReader(vault),
		pendingOps:       make(map[string]fsnotify.Op),
		debounceWindow:   500 * time.Millisecond,
		reconciledHashes: make(map[string]string),
		errors:           make(chan error, 10),
		done:             make(chan struct{}),
	}

	for _, opt := range opts {
		opt(w)
	}

	return w, nil
}

func (w *Watcher) Start(ctx context.Context) error {
	w.ctx, w.cancel = context.WithCancel(ctx)

	projectsPath := filepath.Join(w.vault.RootPath(), "projects")
	if err := w.addRecursive(projectsPath); err != nil {
		return fmt.Errorf("watching projects directory: %w", err)
	}

	go w.eventLoop()

	return nil
}

func (w *Watcher) addRecursive(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			if info.Name() == "assets" {
				return filepath.SkipDir
			}
			if err := w.watcher.Add(path); err != nil {
				return fmt.Errorf("adding directory %s: %w", path, err)
			}
		}

		return nil
	})
}

func (w *Watcher) eventLoop() {
	defer close(w.done)

	for {
		select {
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			w.handleEvent(event)

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			w.handleError(err)

		case <-w.ctx.Done():
			return
		}
	}
}

func (w *Watcher) handleEvent(event fsnotify.Event) {
	if event.Op&fsnotify.Create == fsnotify.Create {
		info, err := os.Stat(event.Name)
		if err == nil && info.IsDir() {
			if err := w.watchNewDir(event.Name); err != nil {
				w.handleError(fmt.Errorf("watching new directory %s: %w", event.Name, err))
			}
			return
		}
	}

	if !isDocumentFile(event.Name) && !isJournalFile(event.Name) {
		return
	}

	relPath, err := w.vault.RelativePath(event.Name)
	if err != nil {
		w.handleError(fmt.Errorf("converting to relative path: %w", err))
		return
	}

	w.scheduleIndexing(relPath, event.Op)
}

// watchNewDir watches a directory that appeared after Start and schedules any
// documents already inside it: files created before the watch was added (a
// git pull, or a dir created and populated faster than this event is handled)
// emit no event of their own.
func (w *Watcher) watchNewDir(root string) error {
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "assets" {
				return filepath.SkipDir
			}
			if err := w.watcher.Add(path); err != nil {
				w.handleError(fmt.Errorf("watching %s: %w", path, err))
			}
			return nil
		}
		if !isDocumentFile(path) && !isJournalFile(path) {
			return nil
		}
		relPath, err := w.vault.RelativePath(path)
		if err != nil {
			return fmt.Errorf("converting to relative path: %w", err)
		}
		w.scheduleIndexing(relPath, fsnotify.Create)
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func isDocumentFile(path string) bool {
	return strings.Contains(filepath.ToSlash(path), "projects/") && document.IsDocumentFileName(filepath.Base(path))
}

func isJournalFile(path string) bool {
	return filepath.Base(filepath.Dir(path)) == "journal" &&
		filepath.Ext(path) == ".json" &&
		journal.ValidateDate(strings.TrimSuffix(filepath.Base(path), ".json")) == nil
}

func (w *Watcher) scheduleIndexing(relPath string, op fsnotify.Op) {
	w.debounceMu.Lock()
	defer w.debounceMu.Unlock()

	w.pendingOps[relPath] |= op
	if w.flushTimer != nil {
		return
	}
	// Arm once per batch: a continuous event stream (git pull, kqueue re-scans)
	// must not postpone indexing indefinitely.
	w.flushTimer = time.AfterFunc(w.debounceWindow, w.flush)
}

func (w *Watcher) flush() {
	w.flushMu.Lock()
	defer w.flushMu.Unlock()

	w.debounceMu.Lock()
	pending := w.pendingOps
	w.pendingOps = make(map[string]fsnotify.Op)
	w.flushTimer = nil
	w.debounceMu.Unlock()

	for relPath, op := range pending {
		w.executeIndexing(relPath, op)
	}
}

// executeIndexing dispatches on whether the file still exists rather than on
// op order, so coalesced sequences like Write+Remove or Remove+Create (atomic
// replace) resolve to the file's final state.
func (w *Watcher) executeIndexing(relPath string, op fsnotify.Op) {
	if op == 0 || op == fsnotify.Chmod {
		return
	}
	ctx := context.Background()

	if isJournalPath(relPath) {
		alias, date := parseJournalPath(relPath)
		if err := w.indexer.ReindexJournalDate(ctx, alias, date); err != nil {
			w.handleError(fmt.Errorf("reindexing journal %s: %w", relPath, err))
		}
		return
	}

	absPath, err := w.vault.DocumentPath(relPath)
	if err != nil {
		w.handleError(fmt.Errorf("resolving %s: %w", relPath, err))
		return
	}

	if _, err := os.Stat(absPath); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			w.handleError(fmt.Errorf("checking %s: %w", relPath, err))
			return
		}
		w.forgetReconciled(relPath)
		if err := w.indexer.RemoveDocumentCompletely(ctx, relPath); err != nil {
			if !strings.Contains(err.Error(), "not found") {
				w.handleError(fmt.Errorf("removing %s: %w", relPath, err))
			}
		}
		if w.eventBus != nil {
			w.eventBus.Emit(events.EntryExternalChange, events.EntryExternalChangeData{
				Path:    relPath,
				Deleted: true,
			})
		}
		return
	}

	// Compare the on-disk content against the last version the app reconciled.
	// If they match, this write was made by the app itself (Save already indexed
	// it), so skip re-indexing and don't report a phantom external change. This
	// is timing-independent: it reads the actual file state rather than relying
	// on a suppression flag that may have expired by the time this runs.
	diskHash, ok := w.diskContentHash(relPath)
	if ok && w.isReconciled(relPath, diskHash) {
		return
	}

	if err := w.indexer.IndexDocument(ctx, relPath); err != nil {
		w.handleError(fmt.Errorf("indexing %s: %w", relPath, err))
		return
	}
	// Record what we just reconciled so a duplicate event for the same content
	// (or a later app write) is recognized and not reported again.
	if ok {
		w.setReconciled(relPath, diskHash)
	}
	if w.eventBus != nil {
		w.eventBus.Emit(events.EntryExternalChange, events.EntryExternalChangeData{
			Path: relPath,
		})
	}
}

func (w *Watcher) Stop() error {
	if w.cancel != nil {
		w.cancel()
	}

	<-w.done

	w.debounceMu.Lock()
	if w.flushTimer != nil {
		w.flushTimer.Stop()
		w.flushTimer = nil
	}
	w.pendingOps = make(map[string]fsnotify.Op)
	w.debounceMu.Unlock()

	if err := w.watcher.Close(); err != nil {
		return fmt.Errorf("closing watcher: %w", err)
	}

	return nil
}

func (w *Watcher) Errors() <-chan error {
	return w.errors
}

func (w *Watcher) handleError(err error) {
	select {
	case w.errors <- err:
	default:
	}
}

// NoteAppWrite records the content hash the app has just written for relPath.
// The next filesystem event whose on-disk content hashes to the same value is
// recognized as the app's own write and ignored, so the app never sees a
// phantom external-change for its own saves. contentHash must be computed the
// same way the watcher computes it (ComputeFileHash of the parsed document).
func (w *Watcher) NoteAppWrite(relPath, contentHash string) {
	if contentHash == "" {
		return
	}
	w.setReconciled(relPath, contentHash)
}

// setReconciled records contentHash as the latest version the watcher has
// reconciled for relPath.
func (w *Watcher) setReconciled(relPath, contentHash string) {
	w.hashMu.Lock()
	defer w.hashMu.Unlock()
	w.reconciledHashes[relPath] = contentHash
}

// forgetReconciled drops any reconciled hash for relPath, e.g. after the file
// is removed or renamed away.
func (w *Watcher) forgetReconciled(relPath string) {
	w.hashMu.Lock()
	defer w.hashMu.Unlock()
	delete(w.reconciledHashes, relPath)
}

// isReconciled reports whether diskHash matches the last version the app has
// already reconciled for relPath.
func (w *Watcher) isReconciled(relPath, diskHash string) bool {
	w.hashMu.Lock()
	defer w.hashMu.Unlock()
	return w.reconciledHashes[relPath] == diskHash
}

// diskContentHash reads the document at relPath and returns its content hash.
// The second return is false if the file could not be read or parsed, in which
// case the caller treats the change as external (the safe direction).
func (w *Watcher) diskContentHash(relPath string) (string, bool) {
	df, err := w.fileReader.ReadFile(relPath)
	if err != nil {
		return "", false
	}
	return document.ComputeFileHash(df), true
}
