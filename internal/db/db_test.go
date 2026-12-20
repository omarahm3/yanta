package db

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenIndex_QuarantinesCorruptFile(t *testing.T) {
	t.Run("corrupt file is quarantined and replaced", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "yanta.db")
		garbage := bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 2048)
		if err := os.WriteFile(path, garbage, 0o644); err != nil {
			t.Fatalf("write garbage: %v", err)
		}

		database, quarantined, err := OpenIndex(path)
		if err != nil {
			t.Fatalf("OpenIndex: %v", err)
		}
		defer database.Close()

		if quarantined == "" {
			t.Fatal("expected a quarantine path")
		}
		kept, err := os.ReadFile(quarantined)
		if err != nil {
			t.Fatalf("read quarantined file: %v", err)
		}
		if !bytes.Equal(kept, garbage) {
			t.Error("quarantined file must keep the original bytes")
		}
		var n int
		if err := database.QueryRow("SELECT count(*) FROM project").Scan(&n); err != nil {
			t.Errorf("fresh DB not migrated: %v", err)
		}
	})

	t.Run("healthy DB is not quarantined", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "yanta.db")
		first, _, err := OpenIndex(path)
		if err != nil {
			t.Fatalf("first OpenIndex: %v", err)
		}
		if err := first.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}

		database, quarantined, err := OpenIndex(path)
		if err != nil {
			t.Fatalf("OpenIndex: %v", err)
		}
		defer database.Close()
		if quarantined != "" {
			t.Errorf("quarantined = %q, want empty", quarantined)
		}
	})
}
