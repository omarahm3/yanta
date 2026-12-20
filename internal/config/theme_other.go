//go:build !windows

package config

import "github.com/wailsapp/wails/v3/pkg/application"

// SystemPrefersDark reports the OS appearance. It is false until the Wails
// platform impl exists (before Run), so callers re-apply at ApplicationStarted.
func SystemPrefersDark() bool {
	return application.Get().Env.IsDarkMode()
}

func syncNativeWindowTheme(_ *application.WebviewWindow, _ string) {}
