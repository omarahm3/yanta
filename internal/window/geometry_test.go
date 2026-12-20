package window

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/application"

	"yanta/internal/config"
)

func TestClampToVisibleArea_EmptyScreens(t *testing.T) {
	saved := application.Rect{X: 100, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, nil)

	assert.Equal(t, 100, result.X)
	assert.Equal(t, 100, result.Y)
	assert.Equal(t, DefaultWidth, result.Width)
	assert.Equal(t, DefaultHeight, result.Height)
}

func TestClampToVisibleArea_VisibleOnPrimary(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 100, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	assert.Equal(t, saved, result)
}

func TestClampToVisibleArea_PartiallyOffScreen_Right(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 1800, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	assert.Equal(t, 1120, result.X) // 1920 - 800
	assert.Equal(t, 100, result.Y)
	assert.Equal(t, 800, result.Width)
	assert.Equal(t, 600, result.Height)
}

func TestClampToVisibleArea_PartiallyOffScreen_Bottom(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 100, Y: 900, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	assert.Equal(t, 100, result.X)
	assert.Equal(t, 480, result.Y) // 1080 - 600
	assert.Equal(t, 800, result.Width)
	assert.Equal(t, 600, result.Height)
}

func TestClampToVisibleArea_CompletelyOffScreen(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 5000, Y: 5000, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Should be centered on primary
	expectedX := (1920 - DefaultWidth) / 2
	expectedY := (1080 - DefaultHeight) / 2
	assert.Equal(t, expectedX, result.X)
	assert.Equal(t, expectedY, result.Y)
	assert.Equal(t, DefaultWidth, result.Width)
	assert.Equal(t, DefaultHeight, result.Height)
}

func TestClampToVisibleArea_MultiMonitor_LeftScreen(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 1920, Y: 0, Width: 1920, Height: 1080},
		},
		{
			IsPrimary: false,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 500, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Should stay on left screen
	assert.Equal(t, 500, result.X)
	assert.Equal(t, 100, result.Y)
}

func TestClampToVisibleArea_MultiMonitor_RightScreen(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
		{
			IsPrimary: false,
			WorkArea:  application.Rect{X: 1920, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 2500, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Should stay on right screen
	assert.Equal(t, 2500, result.X)
	assert.Equal(t, 100, result.Y)
}

func TestClampToVisibleArea_UnpluggedMonitor(t *testing.T) {
	// Simulate a monitor that was unplugged - saved position is now off-screen
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	// Window was on second monitor at X=2500, but now only primary exists
	saved := application.Rect{X: 2500, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Should be centered on primary
	expectedX := (1920 - DefaultWidth) / 2
	expectedY := (1080 - DefaultHeight) / 2
	assert.Equal(t, expectedX, result.X)
	assert.Equal(t, expectedY, result.Y)
}

func TestClampToVisibleArea_WindowLargerThanScreen(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 800, Height: 600},
		},
	}
	saved := application.Rect{X: 100, Y: 100, Width: 1920, Height: 1080}
	result := ClampToVisibleArea(saved, screens)

	// Should be clamped to screen size
	assert.Equal(t, 0, result.X)
	assert.Equal(t, 0, result.Y)
	assert.Equal(t, 800, result.Width)
	assert.Equal(t, 600, result.Height)
}

func TestClampToVisibleArea_NegativeCoordinates(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: -1920, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: -500, Y: 100, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Window right edge (300) is off-screen (work area ends at 0), so clamp to -800
	assert.Equal(t, -800, result.X)
	assert.Equal(t, 100, result.Y)
}

func TestClampToVisibleArea_NoPrimaryScreen(t *testing.T) {
	screens := []*application.Screen{
		{
			IsPrimary: false,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
	}
	saved := application.Rect{X: 5000, Y: 5000, Width: 800, Height: 600}
	result := ClampToVisibleArea(saved, screens)

	// Should use first screen as fallback
	expectedX := (1920 - DefaultWidth) / 2
	expectedY := (1080 - DefaultHeight) / 2
	assert.Equal(t, expectedX, result.X)
	assert.Equal(t, expectedY, result.Y)
}

func TestClampToVisibleArea_SecondaryMonitor_NonZeroOrigin(t *testing.T) {
	// Secondary monitor at X=1920 (right of primary)
	screens := []*application.Screen{
		{
			IsPrimary: true,
			WorkArea:  application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080},
		},
		{
			IsPrimary: false,
			WorkArea:  application.Rect{X: 1920, Y: 0, Width: 2560, Height: 1440},
		},
	}
	// Window saved on secondary monitor
	saved := application.Rect{X: 2500, Y: 200, Width: 1200, Height: 900}
	result := ClampToVisibleArea(saved, screens)

	// Should stay on secondary monitor with same coordinates
	assert.Equal(t, 2500, result.X)
	assert.Equal(t, 200, result.Y)
	assert.Equal(t, 1200, result.Width)
	assert.Equal(t, 900, result.Height)
}

func TestGeometryToSave(t *testing.T) {
	prev := config.WindowGeometry{X: 10, Y: 20, Width: 900, Height: 700}

	_, ok := GeometryToSave(prev, application.Rect{X: -32000, Y: -32000, Width: 160, Height: 28}, false, true, false)
	assert.False(t, ok, "minimised")

	_, ok = GeometryToSave(prev, application.Rect{X: 0, Y: 0, Width: 2560, Height: 1440}, false, false, true)
	assert.False(t, ok, "fullscreen")

	geom, ok := GeometryToSave(prev, application.Rect{X: 0, Y: 0, Width: 2560, Height: 1400}, true, false, false)
	assert.True(t, ok)
	assert.Equal(t, config.WindowGeometry{X: 10, Y: 20, Width: 900, Height: 700, Maximised: true}, geom)

	geom, ok = GeometryToSave(prev, application.Rect{X: 50, Y: 60, Width: 800, Height: 600}, false, false, false)
	assert.True(t, ok)
	assert.Equal(t, config.WindowGeometry{X: 50, Y: 60, Width: 800, Height: 600}, geom)
}

func TestGeometryWriterCoalesces(t *testing.T) {
	var persisted []config.WindowGeometry
	w := NewGeometryWriter(config.WindowGeometry{X: -1}, time.Hour, func(g config.WindowGeometry) error {
		persisted = append(persisted, g)
		return nil
	})

	for x := 1; x <= 50; x++ {
		w.Schedule(config.WindowGeometry{X: x, Width: 800, Height: 600})
	}
	assert.Equal(t, 50, w.Last().X)
	assert.NoError(t, w.Flush())
	assert.NoError(t, w.Flush())

	assert.Len(t, persisted, 1)
	assert.Equal(t, 50, persisted[0].X)
}
