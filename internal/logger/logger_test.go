package logger

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestTestRunsDoNotWriteToDefaultLogFile ensures `go test` runs never touch
// the user's ~/.yanta/logs/yanta.log. Regression guard for a bug where the
// test suite appended hundreds of "expected" error lines to the real log.
func TestTestRunsDoNotWriteToDefaultLogFile(t *testing.T) {
	// Unset any overrides so we hit the default path logic.
	t.Setenv("YANTA_LOG_DIR", "")
	t.Setenv("YANTA_LOG_FILE", "")

	if !isTestBinary() {
		t.Fatal("isTestBinary() returned false inside a go-test run")
	}

	cfg := DefaultConfig()
	if err := Init(cfg); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer Close()

	// After Init, no file handle should be open.
	if logFile != nil {
		t.Fatalf("expected no log file to be opened under go test, got %s", logFile.Name())
	}

	// Emit a line; it must not create or grow the default yanta.log.
	defaultPath := filepath.Join(cfg.LogDir, "yanta.log")
	var sizeBefore int64 = -1
	if info, err := os.Stat(defaultPath); err == nil {
		sizeBefore = info.Size()
	}

	Error("this log line must not be written to the user's yanta.log")

	if info, err := os.Stat(defaultPath); err == nil {
		if sizeBefore >= 0 && info.Size() != sizeBefore {
			t.Fatalf("yanta.log grew during test run: before=%d after=%d", sizeBefore, info.Size())
		}
	}
}

func TestExplicitLogDirOverrideStillWritesFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("YANTA_LOG_DIR", tmp)
	t.Setenv("YANTA_LOG_FILE", "yanta.log")

	cfg := &Config{
		Level:   "info",
		LogFile: "yanta.log",
		LogDir:  tmp,
	}
	if err := Init(cfg); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer Close()

	Info("explicit override should still write")

	p := filepath.Join(tmp, "yanta.log")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatalf("expected log file at %s, got err: %v", p, err)
	}
	if info.Size() == 0 {
		t.Fatal("expected log file to have content when dir/file overrides are set")
	}
}

func TestInitRotatesOversizedLog(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("YANTA_LOG_DIR", tmp)
	logPath := filepath.Join(tmp, "yanta.log")
	if err := os.WriteFile(logPath, make([]byte, 2048), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Init(&Config{Level: "info", LogFile: "yanta.log", LogDir: tmp, MaxSize: 1024}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer Close()

	rotated, err := os.Stat(logPath + ".1")
	if err != nil {
		t.Fatalf("expected rotated log: %v", err)
	}
	if rotated.Size() != 2048 {
		t.Fatalf("rotated log size = %d, want 2048", rotated.Size())
	}
	current, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if current.Size() >= 1024 {
		t.Fatalf("current log size = %d, want < 1024 after rotation", current.Size())
	}
}

func TestInitLogFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions only")
	}
	tmp := t.TempDir()
	t.Setenv("YANTA_LOG_DIR", tmp)
	logPath := filepath.Join(tmp, "yanta.log")
	if err := os.WriteFile(logPath, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(logPath, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := Init(&Config{Level: "info", LogFile: "yanta.log", LogDir: tmp}); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	defer Close()

	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("log file mode = %o, want 600", perm)
	}
}
