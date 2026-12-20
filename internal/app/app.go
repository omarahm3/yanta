// Package app provides the main application structure and lifecycle management for YANTA.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"yanta/internal/asset"
	"yanta/internal/backup"
	"yanta/internal/commandline"
	"yanta/internal/config"
	"yanta/internal/db"
	"yanta/internal/document"
	"yanta/internal/events"
	"yanta/internal/export"
	"yanta/internal/git"
	"yanta/internal/indexer"
	"yanta/internal/journal"
	"yanta/internal/link"
	"yanta/internal/logger"
	"yanta/internal/mcp"
	"yanta/internal/mcpctl"
	"yanta/internal/plugins"
	"yanta/internal/project"
	"yanta/internal/quickcapture"
	"yanta/internal/search"
	"yanta/internal/seed"
	"yanta/internal/system"
	"yanta/internal/tag"
	"yanta/internal/vault"
)

type App struct {
	ctx context.Context

	DB *sql.DB

	Bindings *Bindings

	DBPath string

	syncManager *git.SyncManager
	eventBus    *events.EventBus
	watcher     *indexer.Watcher

	wailsApp   *application.App
	mainWindow *application.WebviewWindow
	notifier   *notifications.NotificationService

	mcpVault   mcp.Vault
	mcpManager *mcpctl.Manager

	quitRequested atomic.Bool
	quitApproved  atomic.Bool

	hotkeyMu          sync.Mutex
	quickCaptureAccel string
}

type Config struct {
	DBPath string
}

// toastEmitter adapts the event bus to git.SyncManager's toast interface,
// keeping the git package free of any dependency on the events/Wails layer.
type toastEmitter struct {
	bus *events.EventBus
}

func (t toastEmitter) EmitToast(kind, message string, durationMs int) {
	t.bus.Emit(events.ToastEvent, map[string]any{
		"type":     kind,
		"message":  message,
		"duration": durationMs,
	})
}

func New(cfg Config) (*App, error) {
	if err := backup.ApplyPendingRestore(); err != nil {
		return nil, fmt.Errorf("applying pending backup restore: %w", err)
	}

	a := &App{
		DBPath: cfg.DBPath,
	}

	var err error
	var quarantinedDB string
	a.DB, quarantinedDB, err = db.OpenIndex(a.DBPath)
	if err != nil {
		return nil, err
	}
	logger.Debugf("database opened: %s", a.DBPath)

	v, err := vault.New(vault.Config{})
	if err != nil {
		return nil, err
	}

	if demoSeedingEnabled() && !v.HasDocuments() {
		if err := db.SeedProjects(a.DB); err != nil {
			logger.Errorf("failed to seed demo projects: %v", err)
			return nil, err
		}
	}

	eventBus := events.NewEventBus()
	a.eventBus = eventBus

	if quarantinedDB != "" {
		logger.Warnf("corrupt index database moved to %s; rebuilding from the vault", quarantinedDB)
		eventBus.Emit(events.ToastEvent, map[string]any{
			"type":    "warning",
			"message": fmt.Sprintf("The search index was damaged and has been rebuilt from your notes. The old file was kept at %s.", quarantinedDB),
		})
	}

	syncManager := git.NewSyncManager(a.DB)
	syncManager.SetEmitter(toastEmitter{eventBus})
	// One lock shared by the automatic and manual sync paths so their git
	// subprocesses never run concurrently on the same repo.
	gitLock := git.NewOperationLock()
	syncManager.SetOperationLock(gitLock)
	a.syncManager = syncManager
	syncManager.Start()
	// Catch up any changes made while the app was closed / after a crash.
	go syncManager.ReconcileOnStartup()

	projectStore := project.NewStore(a.DB)
	documentStore := document.NewStore(a.DB)
	tagStore := tag.NewStore(a.DB)
	linkStore := link.NewStore(a.DB)
	assetStore := asset.NewStore(a.DB)
	ftsStore := search.NewStore(a.DB)

	idx := indexer.New(
		a.DB,
		v,
		documentStore,
		projectStore,
		ftsStore,
		tagStore,
		linkStore,
		assetStore,
		syncManager,
		eventBus,
	)

	watcher, err := indexer.NewWatcher(v, idx, indexer.WithEventBus(eventBus))
	if err != nil {
		logger.Warnf("failed to create file watcher: %v", err)
	}

	projectCache := project.NewCache(projectStore)
	projectService := project.NewService(a.DB, projectStore, projectCache, v, syncManager, eventBus)
	var docWatcher document.Watcher
	if watcher != nil {
		docWatcher = watcher
	}
	documentService := document.NewService(a.DB, documentStore, v, idx, projectCache, eventBus, docWatcher, gitLock)
	documentFileManager := document.NewFileManager(v)
	tagService := tag.NewService(a.DB, tagStore, documentFileManager, documentService, eventBus)
	searchService := search.NewService(a.DB, eventBus)
	systemService := system.NewService(a.DB, eventBus, a.DBPath, idx, gitLock)
	syncManager.SetReindexFunc(idx.ReindexAfterSyncPull)

	assetService := asset.NewService(asset.ServiceConfig{
		DB:          a.DB,
		Store:       assetStore,
		Vault:       v,
		SyncManager: syncManager,
	})

	journalService := journal.NewService(v, eventBus, ftsStore)
	journalService.SetDocumentSaver(documentService)
	journalService.SetSyncNotifier(syncManager)
	journalWailsService := journal.NewWailsService(journalService)
	backupService := backup.NewService()
	backupService.SetRestoreStagedHandler(systemService.ScheduleRestart)
	exportService := export.NewService(export.ServiceConfig{
		DocumentService: documentService,
		Vault:           v,
	})

	logger.Debugf("services created")

	if demoSeedingEnabled() {
		if err := seedDemoDocuments(v, documentStore, idx); err != nil {
			logger.Warnf("failed to seed demo documents: %v", err)
		}
	}

	if err := idx.BackfillArchiveFlags(context.Background()); err != nil {
		return nil, fmt.Errorf("persisting archive state to vault files: %w", err)
	}

	logger.Info("scanning vault for existing documents...")
	corruptPaths, err := idx.ScanAndIndexVault(context.Background())
	if err != nil {
		logger.Errorf("failed to scan and index vault: %v", err)
	}
	if len(corruptPaths) > 0 {
		logger.Warnf("%d vault file(s) or folder(s) skipped on load: %v", len(corruptPaths), corruptPaths)
		eventBus.Emit(events.ToastEvent, map[string]any{
			"type":    "warning",
			"message": fmt.Sprintf("%d vault file(s) or folder(s) could not be loaded and were skipped. Check the logs for details.", len(corruptPaths)),
		})
	}

	if watcher != nil {
		if err := watcher.Start(context.Background()); err != nil {
			logger.Warnf("failed to start file watcher: %v", err)
		} else {
			a.watcher = watcher
			logger.Info("file watcher started for external change detection")
		}
	}

	projectCommands := commandline.NewProjectCommands(
		projectService,
		documentService,
		v,
		syncManager,
	)
	globalCommands := commandline.NewGlobalCommands(projectService, systemService)
	documentCommands := commandline.NewDocumentCommands(documentService, tagService)
	pluginService := plugins.NewService()
	pluginWailsService := plugins.NewWailsService(pluginService)

	logger.Debugf("command handlers created")

	a.mcpVault = &mcpVault{
		documents:    documentService,
		search:       searchService,
		projects:     projectService,
		projectCache: projectCache,
		journal:      journalService,
		tags:         tagService,
	}
	a.mcpManager = mcpctl.NewManager(a.mcpVault)
	mcpService := mcpctl.NewService(a.mcpManager)

	a.Bindings = &Bindings{
		Projects:                 projectService,
		Documents:                documentService,
		Tags:                     tagService,
		Search:                   searchService,
		Plugins:                  pluginWailsService,
		System:                   systemService,
		Assets:                   assetService,
		Journal:                  journalWailsService,
		Config:                   config.NewWailsService(),
		Backup:                   backupService,
		Export:                   exportService,
		ProjectCommands:          projectCommands,
		GlobalCommands:           globalCommands,
		DocumentCommands:         documentCommands,
		MCP:                      mcpService,
		EventBus:                 eventBus,
		shutdownHandler:          a.OnShutdown,
		hotkeyReconfigureHandler: a.ReconfigureHotkeys,
	}

	logger.Debugf("bindings created")

	return a, nil
}

func (a *App) SetWailsApp(app *application.App) {
	a.wailsApp = app

	if a.eventBus != nil && a.mainWindow != nil {
		a.eventBus.Connect(app, a.mainWindow)
	}
}

// SetNotifier wires the native OS notification service used to surface the
// "running in background" hint reliably even after the window is hidden.
func (a *App) SetNotifier(notifier *notifications.NotificationService) {
	a.notifier = notifier
}

func (a *App) SetMainWindow(window *application.WebviewWindow) {
	a.mainWindow = window

	if a.eventBus != nil && a.wailsApp != nil {
		a.eventBus.Connect(a.wailsApp, window)
	}
}

// GetMainWindow returns the main window reference.
func (a *App) GetMainWindow() *application.WebviewWindow {
	return a.mainWindow
}

func (a *App) Startup(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("PANIC during Startup: %v", r)
			a.writeCrashReport("Startup", r)
		}
	}()

	a.ctx = ctx
	logger.Info("application started and ready")

	if a.wailsApp != nil {
		a.wailsApp.Event.Emit(events.AppReady, map[string]any{
			"dbPath":  a.DBPath,
			"version": BuildVersion,
		})
	}

	if a.Bindings != nil && a.Bindings.Config != nil {
		a.Bindings.Config.EmitCurrentTheme()
	}

	if a.Bindings != nil {
		a.Bindings.OnStartup()
	}

	if a.wailsApp != nil {
		a.wailsApp.Event.On("app:quit", func(event *application.CustomEvent) {
			logger.Info("Received app:quit event")
			a.wailsApp.Quit()
		})

		a.wailsApp.Event.On("app:force-quit", func(event *application.CustomEvent) {
			logger.Info("Received app:force-quit event")
			a.wailsApp.Quit()
		})
	}

	sessionType := os.Getenv("XDG_SESSION_TYPE")
	logger.Debugf("XDG_SESSION_TYPE: %s", sessionType)

	// The Wayland portal can wait on a user prompt; keep it off the startup path.
	go func() {
		if err := a.registerGlobalShortcuts(); err != nil {
			logger.Errorf("failed to register global shortcuts: %v", err)
			if a.eventBus != nil {
				a.eventBus.Emit(events.ToastEvent, map[string]any{
					"type":    "warning",
					"message": fmt.Sprintf("Global shortcuts could not be registered: %v", err),
				})
			}
		}
	}()
}

func (a *App) BeforeClose() bool {
	logger.Debug("BeforeClose called")

	if a.Bindings == nil || a.Bindings.System == nil {
		logger.Debug("app not fully initialized, allowing close")
		return false
	}

	keepInBackground := a.Bindings.System.GetKeepInBackground(context.Background())
	logger.Debugf("keepInBackground setting: %v", keepInBackground)

	if keepInBackground {
		logger.Debug("hiding window to background")

		// Prefer a native OS notification: it renders regardless of window
		// visibility, so it survives the Hide() below. The in-webview toast is
		// only a fallback for when the native path is unavailable (e.g. an
		// unsigned macOS build or a Linux session with no notification daemon),
		// since it races against the window being hidden.
		notified := false
		if a.notifier != nil {
			err := a.notifier.SendNotification(notifications.NotificationOptions{
				ID:    "yanta-background",
				Title: "YANTA",
				Body:  backgroundRecoveryMessage,
			})
			if err != nil {
				logger.Debugf("native background notification unavailable, falling back to toast: %v", err)
			} else {
				notified = true
			}
		}
		if !notified && a.wailsApp != nil {
			a.wailsApp.Event.Emit(events.WindowHidden, map[string]any{
				"reason":   "keep_in_background",
				"platform": runtime.GOOS,
			})
		}
		if a.mainWindow != nil {
			a.mainWindow.Hide()
		}
		return true
	}

	logger.Debug("allowing window close")
	return false
}

// Relaunching is listed because Linux desktops without a tray host and
// Wayland compositors that rebind the shortcut leave it as the only way back.
const backgroundRecoveryMessage = "YANTA is running in the background. Press Ctrl+Shift+Y, click the system tray icon, or launch YANTA again to restore."

// ShouldQuit gates every Wails quit path: the first call asks the frontend to
// flush dirty editors and vetoes the quit, then quits for real once the
// frontend acks or the timeout passes.
func (a *App) ShouldQuit() bool {
	if a.quitApproved.Load() {
		return true
	}
	if !a.quitRequested.CompareAndSwap(false, true) {
		return false
	}
	logger.Debug("quit requested, flushing dirty editors first")
	flushThenQuit(
		func(name string, cb func()) func() {
			return a.wailsApp.Event.On(name, func(*application.CustomEvent) { cb() })
		},
		func(name string) { a.wailsApp.Event.Emit(name, nil) },
		func() {
			a.quitApproved.Store(true)
			a.wailsApp.Quit()
		},
		3*time.Second,
	)
	return false
}

func (a *App) QuitApproved() bool {
	return a.quitApproved.Load()
}

func flushThenQuit(on func(name string, cb func()) func(), emit func(name string), quit func(), timeout time.Duration) {
	flushDone := make(chan struct{})
	var flushOnce sync.Once
	off := on("yanta/app/flush-dirty:ack", func() {
		logger.Debug("Received flush-dirty ack from frontend")
		flushOnce.Do(func() { close(flushDone) })
	})

	emit("yanta/app/flush-dirty")

	go func() {
		select {
		case <-flushDone:
			logger.Debug("Frontend flush completed, quitting")
		case <-time.After(timeout):
			logger.Warnf("Frontend flush timed out (%s), quitting anyway", timeout)
		}
		off()
		quit()
	}()
}

func (a *App) OnShutdown() {
	a.Shutdown()
}

func (a *App) Shutdown() {
	defer func() {
		if r := recover(); r != nil {
			logger.Errorf("PANIC during Shutdown: %v", r)
			a.writeCrashReport("Shutdown", r)
		}
	}()

	logger.Info("application shutdown initiated")

	done := make(chan struct{})
	go func() {
		defer close(done)

		if a.syncManager != nil {
			logger.Debug("shutting down sync manager...")
			a.syncManager.Shutdown()
			logger.Debug("sync manager shut down")
		}

		if a.watcher != nil {
			logger.Debug("stopping file watcher...")
			if err := a.watcher.Stop(); err != nil {
				logger.WithError(err).Warn("failed to stop file watcher")
			} else {
				logger.Debug("file watcher stopped")
			}
		}

		if a.DB != nil {
			logger.Debug("closing database connection...")
			if err := db.CloseDB(a.DB); err != nil {
				logger.Errorf("failed to close database: %v", err)
			} else {
				logger.Debug("database closed successfully")
			}
			a.DB = nil
		}
	}()

	select {
	case <-done:
		logger.Info("application shutdown completed successfully")
	case <-time.After(2 * time.Second):
		logger.Warn("shutdown timeout reached (2s), forcing cleanup completion")
	}

	logger.Debug("calling os.Exit(0) to ensure clean termination")
	os.Exit(0)
}

const restoreAccelerator = "ctrl+shift+y"

func hotkeyAccelerator(mods []string, key string) string {
	parts := make([]string, 0, len(mods)+1)
	for _, m := range mods {
		m = strings.ToLower(m)
		if m == "win" {
			m = "super"
		}
		parts = append(parts, m)
	}
	return strings.Join(append(parts, strings.ToLower(key)), "+")
}

func (a *App) registerGlobalShortcuts() error {
	if a.wailsApp == nil {
		return fmt.Errorf("wails app not set")
	}
	if err := a.wailsApp.GlobalShortcut.Register(restoreAccelerator, func() {
		logger.Debug("Restore hotkey triggered")
		if a.mainWindow != nil {
			a.mainWindow.Show()
			a.mainWindow.Restore()
		}
	}); err != nil {
		return err
	}
	return a.ReconfigureHotkeys(config.GetHotkeyConfig())
}

// ReconfigureHotkeys swaps the Quick Capture global shortcut for cfg.
// Called from system service when hotkey settings change.
func (a *App) ReconfigureHotkeys(cfg config.HotkeyConfig) error {
	if a.wailsApp == nil {
		return fmt.Errorf("wails app not set")
	}
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()

	if a.quickCaptureAccel != "" {
		if err := a.wailsApp.GlobalShortcut.Unregister(a.quickCaptureAccel); err != nil {
			return fmt.Errorf("unregister Quick Capture shortcut %s: %w", a.quickCaptureAccel, err)
		}
		a.quickCaptureAccel = ""
	}
	if !cfg.QuickCaptureEnabled {
		return nil
	}
	accel := hotkeyAccelerator(cfg.QuickCaptureModifiers, cfg.QuickCaptureKey)
	if err := a.wailsApp.GlobalShortcut.Register(accel, quickcapture.ShowWindow); err != nil {
		return err
	}
	a.quickCaptureAccel = accel
	return nil
}

func (a *App) writeCrashReport(location string, panicValue any) {
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	crashFile := fmt.Sprintf("crash-%s-%s.log", location, timestamp)

	var crashPath string
	if root := config.GetAppRootDirectory(); root != "" {
		crashDir := filepath.Join(root, "crashes")
		if err := os.MkdirAll(crashDir, 0o755); err == nil {
			crashPath = filepath.Join(crashDir, crashFile)
		}
	}
	if crashPath == "" {
		crashPath = crashFile
	}

	f, err := os.OpenFile(crashPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		logger.Errorf("failed to create crash report: %v", err)
		return
	}
	defer f.Close()

	fmt.Fprintf(f, "=== YANTA CRASH REPORT ===\n")
	fmt.Fprintf(f, "Time: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(f, "Location: %s\n", location)
	fmt.Fprintf(f, "Version: %s\n", BuildVersion)
	fmt.Fprintf(f, "Database: %s\n\n", a.DBPath)
	fmt.Fprintf(f, "Panic Value:\n%v\n\n", panicValue)
	fmt.Fprintf(f, "Stack Trace:\n")

	buf := make([]byte, 4096)
	n := runtime.Stack(buf, false)
	fmt.Fprintf(f, "%s\n", buf[:n])

	logger.Infof("crash report written to: %s", crashPath)
}

// demoSeedingEnabled reports whether the app should pre-populate a fresh vault
// with demo projects and documents. It is OFF by default so a first run lands on
// the guided onboarding flow (YANA-5) with an empty, user-owned vault instead of
// sample clutter. Set YANTA_SEED_DEMO=1 to restore demo content (useful for dev
// and screenshots).
func demoSeedingEnabled() bool {
	return os.Getenv("YANTA_SEED_DEMO") == "1"
}

func seedDemoDocuments(v *vault.Vault, docStore *document.Store, idx *indexer.Indexer) error {
	ctx := context.Background()

	if v.HasDocuments() {
		logger.Debug("vault already has documents on disk, skipping seed")
		return nil
	}

	docs, err := docStore.Get(ctx, &document.GetFilters{})
	if err != nil {
		return err
	}

	if len(docs) > 0 {
		logger.Debug("documents already exist in database, skipping seed")
		return nil
	}

	logger.Info("seeding demo documents...")

	demoDocuments := seed.GetDemoDocuments()
	fileWriter := document.NewFileWriter(v)

	for _, seedDoc := range demoDocuments {
		if err := document.ValidateBlockNoteStructure(seedDoc.Blocks); err != nil {
			return fmt.Errorf(
				"seed document '%s' has invalid BlockNote structure: %w",
				seedDoc.Title,
				err,
			)
		}

		now := time.Now()
		docFile := &document.DocumentFile{
			Meta: document.DocumentMeta{
				Project: seedDoc.ProjectAlias,
				Title:   seedDoc.Title,
				Tags:    seedDoc.Tags,
				Aliases: []string{},
				Created: now,
				Updated: now,
			},
			Blocks: seedDoc.Blocks,
		}

		timestamp := now.UnixMicro()
		aliasSlug := strings.TrimPrefix(seedDoc.ProjectAlias, "@")
		filename := fmt.Sprintf("doc-%s-%d.json", aliasSlug, timestamp)
		relativePath := fmt.Sprintf("projects/%s/%s", seedDoc.ProjectAlias, filename)

		if err := fileWriter.WriteFile(relativePath, docFile); err != nil {
			logger.Errorf("failed to write seed document: %v", err)
			continue
		}

		if err := idx.IndexDocument(ctx, relativePath); err != nil {
			logger.Errorf("failed to index seed document: %v", err)
			continue
		}

		logger.Debugf("seeded document: %s (%s)", seedDoc.Title, relativePath)
	}

	logger.Info("demo documents seeded successfully")
	return nil
}
