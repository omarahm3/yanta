package config

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowBackgroundColour(t *testing.T) {
	light := application.NewRGBA(244, 246, 248, 255)
	dark := application.NewRGBA(35, 38, 41, 255)
	cases := []struct {
		theme      string
		systemDark bool
		want       application.RGBA
	}{
		{ThemeLight, true, light},
		{ThemeDark, false, dark},
		{ThemeSystem, false, light},
		{ThemeSystem, true, dark},
	}
	for _, c := range cases {
		if got := WindowBackgroundColour(c.theme, c.systemDark); got != c.want {
			t.Errorf("WindowBackgroundColour(%q, %v) = %v, want %v", c.theme, c.systemDark, got, c.want)
		}
	}
}
