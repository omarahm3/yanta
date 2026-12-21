package testenv

import (
	"os"
	"testing"
)

func TestSetTestHome_ClearsAppHome(t *testing.T) {
	const sentinel = "/sentinel/yanta-home"
	t.Setenv("YANTA_HOME", sentinel)

	t.Run("isolated", func(t *testing.T) {
		dir := t.TempDir()
		SetTestHome(t, dir)

		if got := os.Getenv("YANTA_HOME"); got != "" {
			t.Fatalf("YANTA_HOME = %q, want empty", got)
		}
		if got := os.Getenv("HOME"); got != dir {
			t.Fatalf("HOME = %q, want %q", got, dir)
		}
	})

	if got := os.Getenv("YANTA_HOME"); got != sentinel {
		t.Fatalf("YANTA_HOME after subtest = %q, want %q", got, sentinel)
	}
}
