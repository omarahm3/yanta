// Package quickcapture provides Quick Capture window management for Yanta.
// See PRD Section 7.2 for window specifications.
package quickcapture

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"yanta/internal/logger"
)

const (
	WindowWidth  = 500
	WindowHeight = 200
)

var (
	quickCaptureWindow *application.WebviewWindow
	windowMutex        sync.Mutex
	wailsApp           *application.App
)

// SetApp sets the Wails application reference for window creation.
func SetApp(app *application.App) {
	windowMutex.Lock()
	defer windowMutex.Unlock()
	wailsApp = app
}

// CreateWindow creates and returns a new Quick Capture window.
// The window is frameless, always-on-top, centered, and non-resizable per PRD specs.
func CreateWindow(app *application.App) *application.WebviewWindow {
	windowMutex.Lock()
	defer windowMutex.Unlock()
	return createLocked(app)
}

// createLocked requires windowMutex to be held.
func createLocked(app *application.App) *application.WebviewWindow {
	if quickCaptureWindow != nil {
		logger.Debug("closing existing Quick Capture window")
		quickCaptureWindow.Close()
		quickCaptureWindow = nil
	}

	logger.Debug("creating Quick Capture window")

	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Quick Capture",
		Width:            WindowWidth,
		Height:           WindowHeight,
		MinWidth:         WindowWidth,
		MinHeight:        WindowHeight,
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           false,
		DisableResize:    true,
		URL:              "/?mode=quick-capture",
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		BackgroundType:   application.BackgroundTypeTransparent,
		Mac: application.MacWindow{
			TitleBar:   application.MacTitleBarHidden,
			Appearance: application.NSAppearanceNameDarkAqua,
			Backdrop:   application.MacBackdropTransparent,
		},
		Windows: application.WindowsWindow{
			Theme: application.Dark,
		},
		Linux: application.LinuxWindow{
			WebviewGpuPolicy: application.WebviewGpuPolicyOnDemand,
		},
	})

	w.Center()

	// Hooks run asynchronously, possibly after a replacement window was
	// assigned, so only clear the reference if it is still this window.
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		logger.Debug("Quick Capture window closing")
		windowMutex.Lock()
		if quickCaptureWindow == w {
			quickCaptureWindow = nil
		}
		windowMutex.Unlock()
	})

	quickCaptureWindow = w
	logger.Info("Quick Capture window created")
	return w
}

// ShowWindow shows and focuses the Quick Capture window.
// If no window exists, creates one first.
func ShowWindow() {
	windowMutex.Lock()
	defer windowMutex.Unlock()

	if quickCaptureWindow == nil {
		if wailsApp == nil {
			logger.Error("cannot show Quick Capture: app not set")
			return
		}
		createLocked(wailsApp)
	}

	quickCaptureWindow.Show()
	quickCaptureWindow.Focus()
	logger.Debug("Quick Capture window shown and focused")
}

// CloseWindow closes the Quick Capture window.
func CloseWindow() {
	windowMutex.Lock()
	defer windowMutex.Unlock()

	if quickCaptureWindow != nil {
		quickCaptureWindow.Close()
		quickCaptureWindow = nil
		logger.Debug("Quick Capture window closed")
	}
}

// IsWindowOpen returns true if the Quick Capture window exists and is open.
func IsWindowOpen() bool {
	windowMutex.Lock()
	defer windowMutex.Unlock()
	return quickCaptureWindow != nil
}
