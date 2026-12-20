package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestWriteFileAtomic(t *testing.T) {
	tempDir := t.TempDir()
	targetPath := filepath.Join(tempDir, "test.json")
	testData := []byte(`{"test": "data"}`)

	if err := WriteFileAtomic(targetPath, testData, 0o600); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}

	readData, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("Failed to read file: %v", err)
	}
	if string(readData) != string(testData) {
		t.Errorf("File content = %q, want %q", string(readData), string(testData))
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(targetPath)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want 600", info.Mode().Perm())
		}
	}

	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			t.Errorf("Temp file left behind: %s", entry.Name())
		}
	}
}

func TestWriteFileAtomic_RetriesWhileTargetHeldOpen(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("rename-over-open-file sharing violations only occur on Windows")
	}
	targetPath := filepath.Join(t.TempDir(), "doc.json")
	if err := os.WriteFile(targetPath, []byte("old"), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	f, err := os.Open(targetPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = f.Close()
	}()

	if err := WriteFileAtomic(targetPath, []byte("new"), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}
	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "new" {
		t.Errorf("content = %q, want %q", got, "new")
	}
}
