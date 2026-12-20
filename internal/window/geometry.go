package window

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"yanta/internal/config"
	"yanta/internal/logger"
)

// GeometryWriter keeps the latest window geometry in memory and persists it
// after a trailing debounce, so a drag does not rewrite config.toml per event.
type GeometryWriter struct {
	mu      sync.Mutex
	timer   *time.Timer
	last    config.WindowGeometry
	pending bool
	delay   time.Duration
	persist func(config.WindowGeometry) error
}

func NewGeometryWriter(initial config.WindowGeometry, delay time.Duration, persist func(config.WindowGeometry) error) *GeometryWriter {
	return &GeometryWriter{last: initial, delay: delay, persist: persist}
}

func (w *GeometryWriter) Last() config.WindowGeometry {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

func (w *GeometryWriter) Schedule(g config.WindowGeometry) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.last = g
	w.pending = true
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(w.delay, func() {
		if err := w.Flush(); err != nil {
			logger.Errorf("failed to save window geometry: %v", err)
		}
	})
}

func (w *GeometryWriter) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	if !w.pending {
		return nil
	}
	w.pending = false
	return w.persist(w.last)
}

// GeometryToSave decides what to persist for the current window state. Minimised
// and fullscreen bounds are transient (Windows parks minimised windows at
// -32000), so they are never saved; maximised keeps the previous normal bounds.
func GeometryToSave(prev config.WindowGeometry, bounds application.Rect, maximised, minimised, fullscreen bool) (config.WindowGeometry, bool) {
	if minimised || fullscreen {
		return prev, false
	}
	if maximised {
		prev.Maximised = true
		return prev, true
	}
	return config.WindowGeometry{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height}, true
}

// ClampToVisibleArea takes a saved window rect and a list of screens, and returns
// a corrected rect that's guaranteed to be visible on at least one screen.
// If the saved rect is completely off-screen, it falls back to centering on the primary screen.
func ClampToVisibleArea(saved application.Rect, screens []*application.Screen) application.Rect {
	if len(screens) == 0 {
		return application.Rect{
			X:      100,
			Y:      100,
			Width:  DefaultWidth,
			Height: DefaultHeight,
		}
	}

	// Find primary screen
	var primary *application.Screen
	for _, s := range screens {
		if s.IsPrimary {
			primary = s
			break
		}
	}
	if primary == nil {
		primary = screens[0]
	}

	// Check if saved rect intersects with any screen's work area
	for _, screen := range screens {
		workArea := screen.WorkArea
		intersection := saved.Intersect(workArea)
		if !intersection.IsEmpty() {
			// At least 1 pixel visible - clamp to work area
			return clampToWorkArea(saved, workArea)
		}
	}

	// Completely off-screen - center on primary
	return centerOnScreen(primary)
}

// clampToWorkArea ensures the rect fits within the work area, preserving size when possible.
func clampToWorkArea(rect, workArea application.Rect) application.Rect {
	result := rect

	// Clamp width/height to work area size
	if result.Width > workArea.Width {
		result.Width = workArea.Width
	}
	if result.Height > workArea.Height {
		result.Height = workArea.Height
	}

	// Clamp position to keep window within work area
	if result.X < workArea.X {
		result.X = workArea.X
	}
	if result.Y < workArea.Y {
		result.Y = workArea.Y
	}
	if result.X+result.Width > workArea.X+workArea.Width {
		result.X = workArea.X + workArea.Width - result.Width
	}
	if result.Y+result.Height > workArea.Y+workArea.Height {
		result.Y = workArea.Y + workArea.Height - result.Height
	}

	return result
}

// centerOnScreen centers a window of default size on the given screen.
func centerOnScreen(screen *application.Screen) application.Rect {
	workArea := screen.WorkArea
	width := DefaultWidth
	height := DefaultHeight

	if width > workArea.Width {
		width = workArea.Width
	}
	if height > workArea.Height {
		height = workArea.Height
	}

	x := workArea.X + (workArea.Width-width)/2
	y := workArea.Y + (workArea.Height-height)/2

	return application.Rect{
		X:      x,
		Y:      y,
		Width:  width,
		Height: height,
	}
}
