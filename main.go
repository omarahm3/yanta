package main

import (
	"context"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	runtimePkg "runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"yanta/internal/app"
	"yanta/internal/asset"
	"yanta/internal/config"
	"yanta/internal/db"
	yantaevents "yanta/internal/events"
	"yanta/internal/logger"
	"yanta/internal/mcpbridge"
	"yanta/internal/nativeinput"
	"yanta/internal/quickcapture"
	windowcfg "yanta/internal/window"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	// `yanta mcp` runs the stdio<->HTTP bridge for external AI agents and exits.
	// Dispatch before any GUI/Wails init so it stays headless and never trips the
	// single-instance guard or spawns a window.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := mcpbridge.Run(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "yanta mcp: "+err.Error())
			os.Exit(1)
		}
		return
	}
	run()
}

func run() {
	restrictUmask()

	if err := config.Init(); err != nil {
		fatalStartup(fmt.Sprintf("Failed to initialize config: %v", err))
	}

	if err := logger.InitFromEnv(); err != nil {
		fatalStartup(fmt.Sprintf("Failed to initialize logger: %v", err))
	}

	logger.Info("starting YANTA...")

	// Check if this is a quick capture launch
	isQuickLaunch := hasQuickFlag(os.Args)
	logger.Infof("quick launch mode: %v", isQuickLaunch)
	singleInstanceID := buildSingleInstanceID()
	logger.Infof("single instance id: %s", singleInstanceID)

	// Native OS notification service, used for the reliable "running in
	// background" hint (see App.BeforeClose). Registered as a Wails service so
	// its platform backend (D-Bus on Linux, etc.) is started with the app.
	notifier := notifications.New()

	var a *app.App
	wailsApp := application.New(application.Options{
		Name:        "YANTA",
		Description: "Your Advanced Note Taking Application",
		Icon:        appIcon,
		// SingleInstance ensures only one Yanta instance runs.
		// Second instance launches trigger OnSecondInstanceLaunch.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: singleInstanceID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				logger.Infof("second instance launched with args: %v", data.Args)

				// Check for --quick or -q flag
				for _, arg := range data.Args {
					if arg == "--quick" || arg == "-q" {
						logger.Info("opening Quick Capture window from second instance")
						quickcapture.ShowWindow()
						return
					}
				}

				// No quick flag - focus main window
				logger.Info("focusing main window from second instance")
				if mainWindow := a.GetMainWindow(); mainWindow != nil {
					mainWindow.Show()
					mainWindow.Focus()
				}
			},
		},

		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(
				createCustomAssetHandler(profileSuffix(config.GetAppRootDirectory()), func() *asset.Service { return a.Bindings.Assets }),
			),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(config.GetAppRootDirectory(), "webview"),
		},
		ShouldQuit: func() bool { return a.ShouldQuit() },
	})

	graphicsState := app.ConfigureGraphicsEnvironment()

	a, err := app.New(app.Config{DBPath: db.DefaultPath()})
	if err != nil {
		logger.Errorf("failed to create app: %v", err)
		fatalStartup(fmt.Sprintf("Failed to create app: %v", err))
	}

	logger.Debug("application container created")

	wailsApp.RegisterService(application.NewService(a.Bindings.Projects))
	wailsApp.RegisterService(application.NewService(a.Bindings.Documents))
	wailsApp.RegisterService(application.NewService(a.Bindings.Tags))
	wailsApp.RegisterService(application.NewService(a.Bindings.Search))
	wailsApp.RegisterService(application.NewService(a.Bindings.Plugins))
	wailsApp.RegisterService(application.NewService(a.Bindings.System))
	wailsApp.RegisterService(application.NewService(a.Bindings.Assets))
	wailsApp.RegisterService(application.NewService(a.Bindings.Journal))
	wailsApp.RegisterService(application.NewService(a.Bindings.Config))
	wailsApp.RegisterService(application.NewService(a.Bindings.Backup))
	wailsApp.RegisterService(application.NewService(a.Bindings.Export))
	wailsApp.RegisterService(application.NewService(a.Bindings.ProjectCommands))
	wailsApp.RegisterService(application.NewService(a.Bindings.GlobalCommands))
	wailsApp.RegisterService(application.NewService(a.Bindings.DocumentCommands))
	wailsApp.RegisterService(application.NewService(a.Bindings.MCP))
	wailsApp.RegisterService(application.NewService(windowcfg.NewService()))
	wailsApp.RegisterService(application.NewService(notifier))

	if err := a.StartMCPIfEnabled(); err != nil {
		logger.Errorf("failed to start MCP server: %v", err)
	}

	startHidden := config.GetStartHidden()
	logger.Infof("start_hidden config: %v", startHidden)

	frameless := config.IsLinuxFrameless()
	logger.Infof(
		"platform: %s, frameless: %v, linux_window_mode: %s",
		runtimePkg.GOOS,
		frameless,
		config.GetLinuxWindowMode(),
	)

	savedGeom := config.GetWindowGeometry()
	logger.Infof("saved window geometry: X=%d Y=%d W=%d H=%d maximised=%v",
		savedGeom.X, savedGeom.Y, savedGeom.Width, savedGeom.Height, savedGeom.Maximised)

	a.SetWailsApp(wailsApp)
	a.SetNotifier(notifier)

	// Set app reference for Quick Capture window creation
	quickcapture.SetApp(wailsApp)

	initTheme := config.GetTheme()
	bgColour := config.WindowBackgroundColour(initTheme, config.SystemPrefersDark())
	macAppearance := application.NSAppearanceNameDarkAqua
	customTheme := getWindowsCustomTheme()
	winTheme := application.Dark

	if initTheme == config.ThemeLight {
		macAppearance = application.NSAppearanceNameAqua
		customTheme = getLightWindowsTheme()
		winTheme = application.Light
	} else if initTheme == config.ThemeSystem {
		macAppearance = ""
		winTheme = application.SystemDefault
	}

	initialWidth := windowcfg.DefaultWidth
	initialHeight := windowcfg.DefaultHeight
	if savedGeom.Width >= windowcfg.MinWidth && savedGeom.Height >= windowcfg.MinHeight {
		initialWidth = savedGeom.Width
		initialHeight = savedGeom.Height
	}

	startState := application.WindowStateNormal
	if savedGeom.Maximised {
		startState = application.WindowStateMaximised
	}

	mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "YANTA",
		Width:            initialWidth,
		Height:           initialHeight,
		MinWidth:         windowcfg.MinWidth,
		MinHeight:        windowcfg.MinHeight,
		Hidden:           startHidden,
		Frameless:        frameless,
		URL:              "/",
		BackgroundColour: bgColour,
		StartState:       startState,
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			Appearance:              macAppearance,
			InvisibleTitleBarHeight: 50,
		},
		Windows: application.WindowsWindow{
			Theme:        winTheme,
			CustomTheme:  customTheme,
			BackdropType: application.Mica,
		},
		Linux: application.LinuxWindow{
			WindowIsTranslucent: false,
			WebviewGpuPolicy:    graphicsState.GpuPolicy,
		},
		// Kill the webview's built-in right-click menu (Reload / Back / Forward /
		// Save as / Print / Inspect). Wails keeps it in debug builds regardless of
		// this flag (debugMode || !DefaultContextMenuDisabled), so devs still get
		// it locally; in a `production`-tagged build debugMode is false and this
		// flag takes effect, leaving only the app's own React context menus.
		DefaultContextMenuDisabled: true,
		EnableFileDrop:             true,
	})

	a.SetMainWindow(mainWindow)
	config.InitWailsService(a.Bindings.Config, a.Bindings.EventBus, mainWindow)

	tray := wailsApp.SystemTray.New()
	tray.SetIcon(appIcon)
	tray.SetTooltip("YANTA")

	trayMenu := application.NewMenu()
	showItem := trayMenu.Add("Show")
	showItem.OnClick(func(ctx *application.Context) {
		mainWindow.Show()
		mainWindow.Restore()
		mainWindow.Focus()
	})
	quickCaptureItem := trayMenu.Add("Quick Capture")
	quickCaptureItem.OnClick(func(ctx *application.Context) {
		quickcapture.ShowWindow()
	})
	trayMenu.AddSeparator()
	quitItem := trayMenu.Add("Quit")
	quitItem.OnClick(func(ctx *application.Context) {
		wailsApp.Quit()
	})
	tray.SetMenu(trayMenu)
	tray.OnClick(func() {
		mainWindow.Show()
		mainWindow.Restore()
		mainWindow.Focus()
	})

	logger.Debug("system tray created")

	// MRG-344: Native application menu
	appMenu := wailsApp.NewMenu()

	// App menu (macOS) / first menu (other platforms)
	appSubMenu := appMenu.AddSubmenu("App")
	aboutItem := appSubMenu.Add("About YANTA")
	aboutItem.OnClick(func(ctx *application.Context) {
		wailsApp.Dialog.Info().
			SetTitle("About YANTA").
			SetMessage(fmt.Sprintf("YANTA\n\nVersion: %s\nCommit: %s\nBuilt: %s", app.BuildVersion, app.BuildCommit, app.BuildDate)).
			Show()
	})
	settingsItem := appSubMenu.Add("Settings")
	settingsItem.OnClick(func(ctx *application.Context) {
		mainWindow.Show()
		mainWindow.Restore()
		mainWindow.Focus()
		mainWindow.ExecJS("window.dispatchEvent(new CustomEvent('yanta:navigate', {detail: {page: 'settings'}}))")
	})
	appSubMenu.AddSeparator()
	if runtimePkg.GOOS == "darwin" {
		appSubMenu.AddRole(application.Hide)
		appSubMenu.AddRole(application.HideOthers)
		appSubMenu.AddSeparator()
	}
	quitAppItem := appSubMenu.Add("Quit")
	quitAppItem.OnClick(func(ctx *application.Context) {
		wailsApp.Quit()
	})

	// File menu
	fileMenu := appMenu.AddSubmenu("File")
	quickCaptureFileItem := fileMenu.Add("Quick Capture")
	quickCaptureFileItem.OnClick(func(ctx *application.Context) {
		quickcapture.ShowWindow()
	})
	syncItem := fileMenu.Add("Sync Now")
	syncItem.OnClick(func(ctx *application.Context) {
		mainWindow.ExecJS("window.dispatchEvent(new CustomEvent('yanta:sync-now'))")
	})

	// Edit menu — use Wails' built-in roles so Undo/Redo/Cut/Copy/Paste/Select All
	// are wired to native (and webview) editing actions with the correct
	// per-platform labels and accelerators, rather than inert plain items.
	editMenu := appMenu.AddSubmenu("Edit")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.SelectAll)

	// View menu
	viewMenu := appMenu.AddSubmenu("View")
	// Webview reload is a dev affordance (it discards in-memory editor state), so
	// it ships only in debug builds. Production-tagged builds omit it entirely.
	if !isProductionBuild {
		reloadItem := viewMenu.Add("Reload")
		reloadItem.SetAccelerator("CmdOrCtrl+R")
		reloadItem.OnClick(func(ctx *application.Context) {
			mainWindow.Reload()
		})
	}
	viewMenu.AddRole(application.ToggleFullscreen)

	if runtimePkg.GOOS == "darwin" {
		appMenu.AddRole(application.WindowMenu)
	}

	wailsApp.Menu.SetApplicationMenu(appMenu)
	logger.Debug("native application menu created")

	wailsApp.Event.OnApplicationEvent(
		events.Common.ApplicationStarted,
		func(event *application.ApplicationEvent) {
			logger.Debug("ApplicationStarted event fired, calling app.Startup()")
			a.Startup(context.Background())
			app.MarkGraphicsStartupSuccessful()

			// Restore window position if not maximised
			if !savedGeom.Maximised && savedGeom.Width >= windowcfg.MinWidth && savedGeom.Height >= windowcfg.MinHeight {
				screens := wailsApp.Screen.GetAll()
				savedRect := application.Rect{
					X:      savedGeom.X,
					Y:      savedGeom.Y,
					Width:  savedGeom.Width,
					Height: savedGeom.Height,
				}
				clamped := windowcfg.ClampToVisibleArea(savedRect, screens)
				mainWindow.SetBounds(clamped)
				logger.Infof("restored window bounds to X=%d Y=%d W=%d H=%d", clamped.X, clamped.Y, clamped.Width, clamped.Height)
			}

			// If this is a quick launch, open Quick Capture window
			if isQuickLaunch {
				logger.Info("opening Quick Capture window on startup")
				quickcapture.CreateWindow(wailsApp)
			}

			// Linux: WebKitGTK claims Ctrl+V before the DOM (and before Wails'
			// bubble-phase key controller) ever sees it, so observe it with a
			// capture-phase GTK controller and surface it to the frontend, which
			// reads the clipboard natively (ReadClipboardImage). No-op elsewhere.
			if runtimePkg.GOOS == "linux" {
				application.InvokeSync(func() {
					nativeinput.AttachCtrlVCapture(mainWindow.NativeWindow(), func() {
						wailsApp.Event.Emit("native:ctrl-v", nil)
					})
				})
				logger.Debug("GTK capture-phase Ctrl+V observer attached")
			}
		},
	)

	geomWriter := windowcfg.NewGeometryWriter(savedGeom, 500*time.Millisecond, config.SetWindowGeometry)

	wailsApp.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) {
		if config.GetTheme() == config.ThemeSystem {
			a.Bindings.Config.EmitCurrentTheme()
		}
	})

	wailsApp.OnShutdown(func() {
		logger.Debug("OnShutdown called")
		if err := geomWriter.Flush(); err != nil {
			logger.Errorf("failed to save window geometry: %v", err)
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := a.StopMCP(shutdownCtx); err != nil {
			logger.Warnf("MCP server shutdown: %v", err)
		}
		cancel()
		a.Shutdown()
	})

	mainWindow.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		logger.Debug("WindowClosing event fired")
		if a.QuitApproved() {
			logger.Debug("quit already approved, allowing close")
			return
		}

		e.Cancel()
		if a.BeforeClose() {
			logger.Debug("Window close prevented, hiding to background")
			return
		}
		logger.Debug("Window close allowed, quitting")
		wailsApp.Quit()
	})

	// WebView2 delivers OS file drops to the DOM, where BlockNote and Excalidraw
	// handle them. WebKitGTK and WKWebView hand them to the native layer instead,
	// so read and forward them here.
	mainWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if runtimePkg.GOOS == "windows" {
			return
		}
		target := e.Context().DropTargetDetails()
		if target == nil {
			logger.Error("files dropped without drop target details")
			return
		}
		files := []asset.DroppedFile{}
		for _, path := range e.Context().DroppedFiles() {
			file, err := asset.ReadDroppedFile(path)
			if err != nil {
				logger.Warnf("rejected dropped file %s: %v", path, err)
				wailsApp.Event.Emit(yantaevents.ToastEvent, map[string]any{
					"type":    "warning",
					"message": fmt.Sprintf("Couldn't add %s: %v", filepath.Base(path), err),
				})
				continue
			}
			files = append(files, file)
		}
		if len(files) == 0 {
			return
		}
		wailsApp.Event.Emit(yantaevents.FilesDropped, map[string]any{"x": target.X, "y": target.Y, "files": files})
	})

	saveGeometry := func() {
		geom, ok := windowcfg.GeometryToSave(geomWriter.Last(), mainWindow.Bounds(), mainWindow.IsMaximised(), mainWindow.IsMinimised(), mainWindow.IsFullscreen())
		if !ok {
			return
		}
		geomWriter.Schedule(geom)
	}

	mainWindow.RegisterHook(events.Common.WindowDidMove, func(e *application.WindowEvent) {
		saveGeometry()
	})

	mainWindow.RegisterHook(events.Common.WindowDidResize, func(e *application.WindowEvent) {
		saveGeometry()
	})

	mainWindow.RegisterHook(events.Common.WindowMaximise, func(e *application.WindowEvent) {
		saveGeometry()
	})

	mainWindow.RegisterHook(events.Common.WindowUnMaximise, func(e *application.WindowEvent) {
		saveGeometry()
	})

	err = wailsApp.Run()
	if err != nil {
		writeStartupError(fmt.Sprintf("Failed to run Wails application: %v", err))
		logger.Errorf("failed to run Wails application: %v", err)
	}

	logger.Debug("Wails application exited")
}

func fatalStartup(message string) {
	body := message
	if path := writeStartupError(message); path != "" {
		body += "\n\nDetails: " + path
	}
	showStartupErrorDialog(body)
	log.Fatal(message)
}

func writeStartupError(message string) string {
	root := config.GetAppRootDirectory()
	if root == "" {
		root = config.GetDataDirectory()
	}
	errorFile := filepath.Join(root, "startup-error.log")
	if err := os.MkdirAll(filepath.Dir(errorFile), 0o755); err != nil {
		return ""
	}
	f, err := os.OpenFile(errorFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return ""
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), message)
	return errorFile
}

func getWindowsCustomTheme() application.ThemeSettings {
	return application.ThemeSettings{
		// Paper & Ink — dark companion: graphite surface #232629, ink #E6E8EB.
		DarkModeActive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(35, 38, 41),
			TitleTextColour: application.NewRGBPtr(230, 232, 235),
			BorderColour:    application.NewRGBPtr(51, 55, 60),
		},
		DarkModeInactive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(31, 34, 37),
			TitleTextColour: application.NewRGBPtr(156, 163, 173),
			BorderColour:    application.NewRGBPtr(42, 46, 50),
		},
		// Paper & Ink — light lead: chrome #F4F6F8, ink #1A1C1F, hairline #E2E5EA.
		LightModeActive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(244, 246, 248),
			TitleTextColour: application.NewRGBPtr(26, 28, 31),
			BorderColour:    application.NewRGBPtr(226, 229, 234),
		},
		LightModeInactive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(238, 240, 243),
			TitleTextColour: application.NewRGBPtr(122, 128, 138),
			BorderColour:    application.NewRGBPtr(226, 229, 234),
		},
	}
}

func getLightWindowsTheme() application.ThemeSettings {
	return application.ThemeSettings{
		LightModeActive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(244, 246, 248),
			TitleTextColour: application.NewRGBPtr(26, 28, 31),
			BorderColour:    application.NewRGBPtr(226, 229, 234),
		},
		LightModeInactive: &application.WindowTheme{
			TitleBarColour:  application.NewRGBPtr(238, 240, 243),
			TitleTextColour: application.NewRGBPtr(122, 128, 138),
			BorderColour:    application.NewRGBPtr(226, 229, 234),
		},
	}
}

func buildSingleInstanceID() string {
	root := config.GetAppRootDirectory()
	if root == "" {
		return "com.yanta.app"
	}
	return "com.yanta.app.h" + profileSuffix(root)
}

// profileSuffix identifies an app root (YANTA_HOME profile) with 16 hex chars.
func profileSuffix(root string) string {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		absRoot = root
	}
	normalized := strings.ToLower(filepath.Clean(absRoot))
	hash := sha1.Sum([]byte(normalized))
	return hex.EncodeToString(hash[:8])
}

// hasQuickFlag checks if --quick or -q flag is present in args
func hasQuickFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--quick" || arg == "-q" {
			return true
		}
	}
	return false
}

func createCustomAssetHandler(profile string, assetService func() *asset.Service) application.Middleware {
	profileScript := []byte(fmt.Sprintf("window.__YANTA_PROFILE__=%q;\n", profile))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Linux/macOS webviews share localStorage across profiles; the page
			// namespaces vault-scoped keys with this id before stores hydrate.
			if r.URL.Path == "/profile.js" {
				w.Header().Set("Content-Type", "text/javascript")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(profileScript)
				return
			}

			// Handle asset uploads via HTTP POST (bypasses Wails RPC URL length limits)
			if strings.HasPrefix(r.URL.Path, "/api/upload") {
				asset.NewUploadHandler(assetService()).ServeHTTP(w, r)
				return
			}

			if !strings.HasPrefix(r.URL.Path, "/assets/") {
				next.ServeHTTP(w, r)
				return
			}

			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}

			trimmed := strings.TrimPrefix(r.URL.Path, "/assets/")
			parts := strings.SplitN(trimmed, "/", 2)
			if len(parts) != 2 {
				// Let the default asset server handle frontend bundles like /assets/index-*.js
				next.ServeHTTP(w, r)
				return
			}

			projectAlias := parts[0]
			if projectAlias == "" || !strings.HasPrefix(projectAlias, "@") {
				next.ServeHTTP(w, r)
				return
			}

			file := parts[1]
			dot := strings.LastIndex(file, ".")
			if dot <= 0 {
				next.ServeHTTP(w, r)
				return
			}

			hash := file[:dot]
			ext := file[dot:]

			path, err := assetService().FilePath(projectAlias, hash, ext)
			if err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}

			w.Header().Set("Content-Type", asset.DetectMIME(ext))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			http.ServeFile(w, r, path)
		})
	}
}
