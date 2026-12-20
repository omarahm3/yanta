package app

import "testing"

func TestHotkeyAccelerator(t *testing.T) {
	cases := []struct {
		mods []string
		key  string
		want string
	}{
		{[]string{"Ctrl", "Shift"}, "N", "ctrl+shift+n"},
		{[]string{"Ctrl", "Win"}, "F1", "ctrl+super+f1"},
		{[]string{"Alt"}, "Space", "alt+space"},
	}
	for _, c := range cases {
		if got := hotkeyAccelerator(c.mods, c.key); got != c.want {
			t.Errorf("hotkeyAccelerator(%v, %q) = %q, want %q", c.mods, c.key, got, c.want)
		}
	}
}
