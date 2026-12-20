//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/w32"

func showStartupErrorDialog(body string) {
	w32.MessageBox(0, body, "YANTA failed to start", w32.MB_OK|w32.MB_ICONERROR)
}
