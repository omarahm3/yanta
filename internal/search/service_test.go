package search

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"yanta/internal/testutil"
)

func TestService_Query_PaginatesMergedResults(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	ctx := context.Background()
	store := NewStore(db)
	seedProject(t, db, "@work")
	for i := range 6 {
		path := fmt.Sprintf("projects/@work/doc-%d.json", i)
		seedDoc(t, db, path, "@work", path, false)
		body := strings.Repeat("alpha ", i+1) + strings.Repeat("filler ", 10)
		if err := store.InsertDocument(ctx, path, "Doc", "", body, ""); err != nil {
			t.Fatalf("insert fts_doc: %v", err)
		}
	}
	for i := range 3 {
		content := strings.Repeat("alpha ", i+1) + "journal"
		if err := store.InsertJournalEntry(ctx, "@work", "2026-01-01", fmt.Sprintf("e%d", i), content, nil); err != nil {
			t.Fatalf("insert journal: %v", err)
		}
	}
	svc := NewService(db, nil)

	var paged []Result
	for offset := 0; offset < 12; offset += 4 {
		page, err := svc.Query(ctx, "alpha", 4, offset)
		if err != nil {
			t.Fatalf("Query offset %d: %v", offset, err)
		}
		paged = append(paged, page...)
	}

	all, err := svc.Query(ctx, "alpha", 200, 0)
	if err != nil {
		t.Fatalf("Query all: %v", err)
	}
	if len(all) != 9 || len(paged) != 9 {
		t.Fatalf("got %d results in one page and %d across pages, want 9", len(all), len(paged))
	}

	for _, r := range all {
		if !strings.Contains(r.Snippet, "<mark>alpha</mark>") {
			t.Errorf("%s snippet %q has no highlighted match", r.ID, r.Snippet)
		}
	}

	seen := make(map[string]bool, len(paged))
	for i, r := range paged {
		if seen[r.ID] {
			t.Errorf("%s appears on more than one page", r.ID)
		}
		seen[r.ID] = true
		if i > 0 && r.rank < paged[i-1].rank {
			t.Errorf("result %d rank %f is better than previous %f", i, r.rank, paged[i-1].rank)
		}
	}

	if _, err := svc.Query(ctx, "alpha", 201, 0); err == nil {
		t.Error("Query with limit 201 returned no error")
	}
	if _, err := svc.Query(ctx, "alpha", 50, math.MaxInt); err == nil {
		t.Error("Query with overflowing offset returned no error")
	}
}
