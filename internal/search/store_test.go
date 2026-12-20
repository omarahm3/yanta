package search

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"yanta/internal/testutil"
)

func TestStore_InsertDocument(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	err := store.InsertDocument(ctx, "projects/@test/doc-1.json", "Test Title", "Heading 1", "Body text", "code block")
	if err != nil {
		t.Fatalf("InsertDocument() failed: %v", err)
	}

	// Verify inserted
	paths, err := store.Search(ctx, "Test")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(paths))
	}

	if paths[0] != "projects/@test/doc-1.json" {
		t.Errorf("Path mismatch: got %s, want projects/@test/doc-1.json", paths[0])
	}
}

func TestStore_DeleteDocument(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Insert
	err := store.InsertDocument(ctx, "projects/@test/doc-1.json", "Test", "", "", "")
	if err != nil {
		t.Fatalf("InsertDocument() failed: %v", err)
	}

	// Delete
	err = store.DeleteDocument(ctx, "projects/@test/doc-1.json")
	if err != nil {
		t.Fatalf("DeleteDocument() failed: %v", err)
	}

	// Verify deleted
	paths, err := store.Search(ctx, "Test")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 results after delete, got %d", len(paths))
	}
}

func TestStore_UpdateDocument(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Insert original
	err := store.InsertDocument(ctx, "projects/@test/doc-1.json", "Original Title", "", "", "")
	if err != nil {
		t.Fatalf("InsertDocument() failed: %v", err)
	}

	// Update
	err = store.UpdateDocument(ctx, "projects/@test/doc-1.json", "Updated Title", "", "", "")
	if err != nil {
		t.Fatalf("UpdateDocument() failed: %v", err)
	}

	// Verify updated (search for new title)
	paths, err := store.Search(ctx, "Updated")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(paths))
	}

	// Verify old title not found
	paths, err = store.Search(ctx, "Original")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 results for old title, got %d", len(paths))
	}
}

func TestStore_Search(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Insert test documents
	docs := []struct {
		path  string
		title string
	}{
		{"projects/@test/doc-1.json", "Go Programming"},
		{"projects/@test/doc-2.json", "JavaScript Basics"},
		{"projects/@test/doc-3.json", "Go Advanced Topics"},
	}

	for _, doc := range docs {
		err := store.InsertDocument(ctx, doc.path, doc.title, "", "", "")
		if err != nil {
			t.Fatalf("InsertDocument() failed: %v", err)
		}
	}

	// Search for "Go"
	paths, err := store.Search(ctx, "Go")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 2 {
		t.Errorf("Expected 2 results for 'Go', got %d", len(paths))
	}

	// Search for "JavaScript"
	paths, err = store.Search(ctx, "JavaScript")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 1 {
		t.Errorf("Expected 1 result for 'JavaScript', got %d", len(paths))
	}

	if paths[0] != "projects/@test/doc-2.json" {
		t.Errorf("Path mismatch: got %s", paths[0])
	}
}

func TestStore_DeleteAll(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Insert multiple documents
	for i := 1; i <= 5; i++ {
		path := fmt.Sprintf("projects/@test/doc-%d.json", i)
		err := store.InsertDocument(ctx, path, "Test", "", "", "")
		if err != nil {
			t.Fatalf("InsertDocument() failed: %v", err)
		}
	}

	// Delete all
	err := store.DeleteAll(ctx)
	if err != nil {
		t.Fatalf("DeleteAll() failed: %v", err)
	}

	// Verify all deleted
	paths, err := store.Search(ctx, "Test")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 results after DeleteAll, got %d", len(paths))
	}
}

func TestStore_InsertDocument_EmptyPath(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	err := store.InsertDocument(ctx, "", "Title", "", "", "")
	if err == nil {
		t.Error("Expected error for empty path, got nil")
	}
}

func TestStore_Search_EmptyQuery(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	_, err := store.Search(ctx, "")
	if err == nil {
		t.Error("Expected error for empty query, got nil")
	}
}

func TestStore_Transaction(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Begin transaction
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx() failed: %v", err)
	}
	defer tx.Rollback()

	// Insert using Tx
	err = store.InsertDocumentTx(ctx, tx, "projects/@test/doc-1.json", "Title", "", "", "")
	if err != nil {
		t.Fatalf("InsertDocumentTx() failed: %v", err)
	}

	// Commit
	if err = tx.Commit(); err != nil {
		t.Fatalf("Commit() failed: %v", err)
	}

	// Verify committed
	paths, err := store.Search(ctx, "Title")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 1 {
		t.Errorf("Expected 1 result, got %d", len(paths))
	}
}

func TestStore_DeleteDocument_NotFound(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Try to delete non-existent document
	err := store.DeleteDocument(ctx, "projects/@test/nonexistent.json")
	if err == nil {
		t.Error("Expected error for non-existent document, got nil")
	}

	if err != nil && err.Error() != "document not found in fts_doc: projects/@test/nonexistent.json" {
		t.Errorf("Unexpected error message: %v", err)
	}
}

func TestStore_UpdateDocument_NonExistent(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Update non-existent document (should insert)
	err := store.UpdateDocument(ctx, "projects/@test/new-doc.json", "New Title", "", "", "")
	if err != nil {
		t.Fatalf("UpdateDocument() on non-existent doc failed: %v", err)
	}

	// Verify inserted
	paths, err := store.Search(ctx, "New")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 1 {
		t.Errorf("Expected 1 result, got %d", len(paths))
	}
}

func TestStore_Search_NoResults(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Search empty database
	paths, err := store.Search(ctx, "nonexistent")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 results, got %d", len(paths))
	}
}

func TestStore_TransactionRollback(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()

	// Begin transaction
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTx() failed: %v", err)
	}

	// Insert using Tx
	err = store.InsertDocumentTx(ctx, tx, "projects/@test/doc-1.json", "Rollback Test", "", "", "")
	if err != nil {
		t.Fatalf("InsertDocumentTx() failed: %v", err)
	}

	// Rollback instead of commit
	tx.Rollback()

	// Verify not inserted
	paths, err := store.Search(ctx, "Rollback")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}

	if len(paths) != 0 {
		t.Errorf("Expected 0 results after rollback, got %d", len(paths))
	}
}

func TestStore_Search_TrailingPunctuationAndSlash(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()
	path := "projects/@test/doc-1.json"

	if err := store.InsertDocument(ctx, path, "Note", "", "Call Bob tomorrow. Read the docs/guide, then done", ""); err != nil {
		t.Fatalf("InsertDocument() failed: %v", err)
	}

	for _, q := range []string{"tomorrow", "guide", "docs"} {
		paths, err := store.Search(ctx, q)
		if err != nil {
			t.Fatalf("Search(%q) failed: %v", q, err)
		}
		if len(paths) != 1 || paths[0] != path {
			t.Errorf("Search(%q) = %v, want [%s]", q, paths, path)
		}
	}
}

func TestStore_UpdateDocument_DeletesByRowid(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	store := NewStore(db)
	ctx := context.Background()
	pathA := "projects/@test/a.json"
	pathB := "projects/@test/b.json"

	if err := store.InsertDocument(ctx, pathA, "A", "", "alpha", ""); err != nil {
		t.Fatalf("InsertDocument(A) failed: %v", err)
	}
	if err := store.InsertDocument(ctx, pathB, "B", "", "alpha", ""); err != nil {
		t.Fatalf("InsertDocument(B) failed: %v", err)
	}
	for range 3 {
		if err := store.UpdateDocument(ctx, pathA, "A", "", "beta", ""); err != nil {
			t.Fatalf("UpdateDocument(A) failed: %v", err)
		}
	}

	var ftsCount, mapCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM fts_doc`).Scan(&ftsCount); err != nil {
		t.Fatalf("count fts_doc: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM fts_doc_rowid`).Scan(&mapCount); err != nil {
		t.Fatalf("count fts_doc_rowid: %v", err)
	}
	if ftsCount != 2 || mapCount != 2 {
		t.Fatalf("fts_doc=%d fts_doc_rowid=%d, want 2 and 2", ftsCount, mapCount)
	}

	var mapRid, ftsRid int64
	if err := db.QueryRowContext(ctx, `SELECT rid FROM fts_doc_rowid WHERE path = ?`, pathA).Scan(&mapRid); err != nil {
		t.Fatalf("map rid: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT rowid FROM fts_doc WHERE path = ?`, pathA).Scan(&ftsRid); err != nil {
		t.Fatalf("fts rowid: %v", err)
	}
	if mapRid != ftsRid {
		t.Errorf("map rid %d != fts_doc rowid %d", mapRid, ftsRid)
	}

	paths, err := store.Search(ctx, "beta")
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}
	if len(paths) != 1 || paths[0] != pathA {
		t.Errorf("Search(beta) = %v, want [%s]", paths, pathA)
	}

	if err := store.DeleteDocument(ctx, pathA); err != nil {
		t.Fatalf("DeleteDocument(A) failed: %v", err)
	}
	if err := store.DeleteDocument(ctx, pathA); !errors.Is(err, ErrFTSDocNotFound) {
		t.Errorf("second DeleteDocument(A) = %v, want ErrFTSDocNotFound", err)
	}
}

func TestSchema_RedundantIndexesDropped(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	var n int
	err := db.QueryRowContext(context.Background(), `
		SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN (
			'idx_doc_has_code', 'idx_doc_has_images', 'idx_doc_has_links', 'idx_doc_mtime',
			'idx_doc_tag_path', 'idx_doc_link_path', 'idx_doc_asset_path', 'idx_project_alias', 'idx_tag_active'
		)`).Scan(&n)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	if n != 0 {
		t.Errorf("%d redundant indexes still present, want 0", n)
	}
}
