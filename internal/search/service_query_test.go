package search

import (
	"context"
	"errors"
	"testing"

	"yanta/internal/testutil"
)

func TestService_Query_MatchesHeadingsAndCode(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	ctx := context.Background()
	path := "projects/@work/plan.json"
	seedProject(t, db, "@work")
	seedDoc(t, db, path, "@work", "Alpha Plan", false)
	if err := NewStore(db).InsertDocument(ctx, path, "Alpha Plan", "Roadmap", "budget review", "kubectl apply"); err != nil {
		t.Fatalf("insert fts_doc: %v", err)
	}

	svc := NewService(db, nil)
	for _, q := range []string{"roadmap", "kubectl"} {
		results, err := svc.Query(ctx, q, 50, 0)
		if err != nil {
			t.Fatalf("Query(%q): %v", q, err)
		}
		if len(results) != 1 || results[0].ID != path {
			t.Errorf("Query(%q) = %+v, want only %s", q, results, path)
		}
	}
}

func TestService_Query_Syntax(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	ctx := context.Background()
	path := "projects/@work/syntax.json"
	seedProject(t, db, "@work")
	seedDoc(t, db, path, "@work", "foo-bar e-mail", false)
	if err := NewStore(db).InsertDocument(ctx, path, "foo-bar e-mail", "", "alpha src/main x=1", ""); err != nil {
		t.Fatalf("insert fts_doc: %v", err)
	}
	svc := NewService(db, nil)

	for _, q := range []string{"e-mail", "foo-bar", "-draft alpha", "src/main", "x=1"} {
		results, err := svc.Query(ctx, q, 50, 0)
		if err != nil {
			t.Errorf("Query(%q): %v", q, err)
			continue
		}
		if len(results) != 1 || results[0].ID != path {
			t.Errorf("Query(%q) = %+v, want only %s", q, results, path)
		}
	}

	for _, q := range []string{"foo!", "http://x.com"} {
		if _, err := svc.Query(ctx, q, 50, 0); err != nil {
			t.Errorf("Query(%q): %v", q, err)
		}
	}

	if _, err := svc.Query(ctx, "-alpha", 50, 0); !errors.Is(err, ErrOnlyNegatedTerms) {
		t.Errorf("Query(-alpha) = %v, want ErrOnlyNegatedTerms", err)
	}
}

func TestService_Query_TagFiltersReturnUniquePaths(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	ctx := context.Background()
	path := "projects/@work/tagged.json"
	seedProject(t, db, "@work")
	seedDoc(t, db, path, "@work", "Tagged", false)
	if _, err := db.ExecContext(ctx, `INSERT INTO tag (name) VALUES ('a'), ('b')`); err != nil {
		t.Fatalf("seed tags: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO doc_tag (path, tag) VALUES (?, 'a'), (?, 'b')`, path, path); err != nil {
		t.Fatalf("seed doc_tag: %v", err)
	}

	results, err := NewService(db, nil).Query(ctx, "tag:a tag:b", 50, 0)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("Query(tag:a tag:b) returned %d results, want 1: %+v", len(results), results)
	}
}

func TestService_Query_FilterOnlyPaginates(t *testing.T) {
	db := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, db)

	ctx := context.Background()
	seedProject(t, db, "@pg")
	for _, name := range []string{"one", "two", "three"} {
		seedDoc(t, db, "projects/@pg/"+name+".json", "@pg", name, false)
	}
	svc := NewService(db, nil)

	first, err := svc.Query(ctx, "project:@pg", 1, 0)
	if err != nil {
		t.Fatalf("Query page 1: %v", err)
	}
	second, err := svc.Query(ctx, "project:@pg", 1, 1)
	if err != nil {
		t.Fatalf("Query page 2: %v", err)
	}
	if len(first) != 1 || len(second) != 1 || first[0].ID == second[0].ID {
		t.Errorf("pages = %+v / %+v, want one distinct result each", first, second)
	}

	all, err := svc.Query(ctx, "project:@pg", 10, 0)
	if err != nil {
		t.Fatalf("Query all: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("Query(project:@pg) returned %d results, want 3", len(all))
	}
}
