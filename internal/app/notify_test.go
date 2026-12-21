package app

import (
	"strings"
	"testing"
)

func TestBackgroundRecoveryMessage(t *testing.T) {
	for _, want := range []string{"Ctrl+Shift+Y", "system tray", "launch YANTA again"} {
		if !strings.Contains(backgroundRecoveryMessage, want) {
			t.Errorf("background message should mention %q, got: %q", want, backgroundRecoveryMessage)
		}
	}
}
