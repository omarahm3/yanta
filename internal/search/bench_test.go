package search

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"yanta/internal/testutil"
)

const benchDocs = 10_000

func benchPath(i int) string {
	return fmt.Sprintf("projects/@bench/doc-%d.json", i)
}

func seedVault(tb testing.TB, db *sql.DB, n int) {
	tb.Helper()
	ctx := context.Background()
	seedProject(tb, db, "@bench")

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	store := NewStore(db)
	body := strings.Repeat("lorem ipsum dolor sit amet alpha ", 60)
	for i := range n {
		path := benchPath(i)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO doc (path, project_alias, title, mtime_ns, size_bytes)
			VALUES (?, '@bench', ?, 0, 0)
		`, path, path); err != nil {
			tb.Fatalf("seed doc %s: %v", path, err)
		}
		if err := store.InsertDocumentTx(ctx, tx, path, fmt.Sprintf("Doc %d", i), "", body, ""); err != nil {
			tb.Fatalf("seed fts_doc %s: %v", path, err)
		}
	}

	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit: %v", err)
	}
}

func BenchmarkUpdateDocumentTx(b *testing.B) {
	db := testutil.SetupTestDB(b)
	defer testutil.CleanupTestDB(b, db)
	seedVault(b, db, benchDocs)

	ctx := context.Background()
	store := NewStore(db)
	for i := 0; b.Loop(); i++ {
		if err := store.UpdateDocument(ctx, benchPath(i%benchDocs), "Updated", "", "alpha beta", ""); err != nil {
			b.Fatalf("UpdateDocument: %v", err)
		}
	}
}

func BenchmarkQuery(b *testing.B) {
	db := testutil.SetupTestDB(b)
	defer testutil.CleanupTestDB(b, db)
	seedVault(b, db, benchDocs)

	ctx := context.Background()
	svc := NewService(db, nil)
	for b.Loop() {
		if _, err := svc.Query(ctx, "alpha", 50, 0); err != nil {
			b.Fatalf("Query: %v", err)
		}
	}
}
