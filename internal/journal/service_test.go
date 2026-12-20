package journal

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"yanta/internal/document"
	"yanta/internal/git"
	"yanta/internal/project"
	"yanta/internal/vault"
)

type stubIndexer struct{}

func (stubIndexer) IndexDocument(context.Context, string) error { return nil }
func (stubIndexer) IndexDocumentFile(context.Context, string, *document.DocumentFile) error {
	return nil
}
func (stubIndexer) ReindexDocument(context.Context, string) error { return nil }
func (stubIndexer) RemoveDocument(context.Context, string) error  { return nil }

type stubProjectCache struct{}

func (stubProjectCache) GetByAlias(context.Context, string) (*project.Project, error) {
	return nil, errors.New("project cache not used in journal tests")
}

type failingSaver struct{ err error }

func (f failingSaver) Save(context.Context, document.SaveRequest) (string, error) {
	return "", f.err
}

func setupTestService(t *testing.T) (*Service, string) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "journal-service-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	v, err := vault.New(vault.Config{RootPath: tmpDir})
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to create vault: %v", err)
	}

	svc := NewService(v, nil, nil) // eventBus and ftsStore nil for tests
	svc.SetDocumentSaver(document.NewService(nil, nil, v, stubIndexer{}, stubProjectCache{}, nil, nil, git.NewOperationLock()))

	return svc, tmpDir
}

func cleanupTestService(tmpDir string) {
	os.RemoveAll(tmpDir)
}

func TestService_AppendEntry_NewDay(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Fix the auth bug",
		Tags:         []string{"urgent", "backend"},
	}

	entry, err := svc.AppendEntry(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry: %v", err)
	}

	if entry == nil {
		t.Fatal("expected non-nil entry")
	}
	if entry.ID == "" {
		t.Error("expected non-empty ID")
	}
	if entry.Content != "Fix the auth bug" {
		t.Errorf("expected content %q, got %q", "Fix the auth bug", entry.Content)
	}
	if len(entry.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(entry.Tags))
	}
}

func TestService_AppendEntry_ExistingDay(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Append first entry
	req1 := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "First entry",
		Tags:         nil,
	}
	_, err := svc.AppendEntry(ctx, req1)
	if err != nil {
		t.Fatalf("failed to append first entry: %v", err)
	}

	// Append second entry
	req2 := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Second entry",
		Tags:         []string{"tag1"},
	}
	_, err = svc.AppendEntry(ctx, req2)
	if err != nil {
		t.Fatalf("failed to append second entry: %v", err)
	}

	// Get today's journal and verify both entries exist
	journal, err := svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("failed to get today: %v", err)
	}

	if len(journal.Entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(journal.Entries))
	}
}

func TestService_AppendEntry_EmptyContent(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "",
		Tags:         nil,
	}

	_, err := svc.AppendEntry(ctx, req)
	if err == nil {
		t.Error("expected error for empty content")
	}
	if !strings.Contains(err.Error(), "content") {
		t.Errorf("expected error about content, got: %v", err)
	}
}

func TestService_AppendEntry_WhitespaceContent(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "   \n\t  ",
		Tags:         nil,
	}

	_, err := svc.AppendEntry(ctx, req)
	if err == nil {
		t.Error("expected error for whitespace-only content")
	}
}

func TestService_GetToday(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Get today when empty
	journal, err := svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("failed to get today: %v", err)
	}
	if len(journal.Entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(journal.Entries))
	}

	// Add entry and get again
	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Test entry",
		Tags:         nil,
	}
	_, err = svc.AppendEntry(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry: %v", err)
	}

	journal, err = svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("failed to get today after append: %v", err)
	}
	if len(journal.Entries) != 1 {
		t.Errorf("expected 1 entry, got %d", len(journal.Entries))
	}
}

func TestService_GetByDate(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Get non-existent date
	journal, err := svc.GetByDate(ctx, "@personal", "2026-01-15")
	if err != nil {
		t.Fatalf("failed to get by date: %v", err)
	}
	if len(journal.Entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(journal.Entries))
	}
}

func TestService_GetByDate_InvalidDateFormat(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	_, err := svc.GetByDate(ctx, "@personal", "invalid-date")
	if err == nil {
		t.Error("expected error for invalid date format")
	}
	if !strings.Contains(err.Error(), "invalid date") {
		t.Errorf("expected invalid date error, got: %v", err)
	}
}

func TestService_DeleteEntry(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create entry
	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "To be deleted",
		Tags:         nil,
	}
	entry, err := svc.AppendEntry(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry: %v", err)
	}

	// Delete the entry
	err = svc.DeleteEntry(ctx, "@personal", TodayDate(), entry.ID)
	if err != nil {
		t.Fatalf("failed to delete entry: %v", err)
	}

	// Verify entry is soft deleted
	journal, err := svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("failed to get today: %v", err)
	}

	// Should still have the entry but marked as deleted
	found := false
	for _, e := range journal.Entries {
		if e.ID == entry.ID {
			found = true
			if !e.Deleted {
				t.Error("expected entry to be marked as deleted")
			}
		}
	}
	if !found {
		t.Error("deleted entry should still exist in file")
	}
}

func TestService_DeleteEntry_NonExistent(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	err := svc.DeleteEntry(ctx, "@personal", TodayDate(), "nonexistent-id")
	if err == nil {
		t.Error("expected error for non-existent entry")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not found error, got: %v", err)
	}
}

func TestService_UpdateEntry(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create entry
	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Original content",
		Tags:         []string{"old-tag"},
	}
	entry, err := svc.AppendEntry(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry: %v", err)
	}

	// Update the entry
	updateReq := UpdateEntryRequest{
		ProjectAlias: "@personal",
		Date:         TodayDate(),
		EntryID:      entry.ID,
		Content:      "Updated content",
		Tags:         []string{"new-tag1", "new-tag2"},
	}
	updatedEntry, err := svc.UpdateEntry(ctx, updateReq)
	if err != nil {
		t.Fatalf("failed to update entry: %v", err)
	}

	if updatedEntry.Content != "Updated content" {
		t.Errorf("expected content %q, got %q", "Updated content", updatedEntry.Content)
	}
	if len(updatedEntry.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(updatedEntry.Tags))
	}
}

func TestService_UpdateEntry_ContentOnly(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create entry with tags
	req := AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Original",
		Tags:         []string{"keep-this"},
	}
	entry, err := svc.AppendEntry(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry: %v", err)
	}

	// Update content only (nil tags means keep existing)
	updateReq := UpdateEntryRequest{
		ProjectAlias: "@personal",
		Date:         TodayDate(),
		EntryID:      entry.ID,
		Content:      "New content",
		Tags:         nil, // nil means keep existing
	}
	updated, err := svc.UpdateEntry(ctx, updateReq)
	if err != nil {
		t.Fatalf("failed to update entry: %v", err)
	}

	if updated.Content != "New content" {
		t.Errorf("expected %q, got %q", "New content", updated.Content)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "keep-this" {
		t.Errorf("tags should be preserved, got %v", updated.Tags)
	}
}

func TestService_ListDates(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create some entries on different dates (using the store directly for specific dates)
	store := NewStore(svc.vault)

	dates := []string{"2026-01-28", "2026-01-29", "2026-01-30"}
	for _, date := range dates {
		file := NewJournalFile("@personal", date)
		entry := NewJournalEntry("Entry for "+date, nil)
		file.AppendEntry(entry)
		if err := store.WriteFile("@personal", date, file); err != nil {
			t.Fatalf("failed to create journal for %s: %v", date, err)
		}
	}

	// List all dates
	listedDates, err := svc.ListDates(ctx, "@personal", 0, 0)
	if err != nil {
		t.Fatalf("failed to list dates: %v", err)
	}

	if len(listedDates) != 3 {
		t.Errorf("expected 3 dates, got %d", len(listedDates))
	}
}

func TestService_ListDates_YearMonth(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	store := NewStore(svc.vault)

	// Create journals in different months
	dates := []string{"2026-01-15", "2026-01-30", "2026-02-01", "2025-12-31"}
	for _, date := range dates {
		file := NewJournalFile("@personal", date)
		if err := store.WriteFile("@personal", date, file); err != nil {
			t.Fatalf("failed to create journal for %s: %v", date, err)
		}
	}

	// List only January 2026
	janDates, err := svc.ListDates(ctx, "@personal", 2026, 1)
	if err != nil {
		t.Fatalf("failed to list dates: %v", err)
	}

	if len(janDates) != 2 {
		t.Errorf("expected 2 dates for Jan 2026, got %d: %v", len(janDates), janDates)
	}
}

func TestService_GetActiveEntries(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create multiple entries
	for i := 0; i < 3; i++ {
		req := AppendEntryRequest{
			ProjectAlias: "@personal",
			Content:      "Entry " + string(rune('A'+i)),
			Tags:         nil,
		}
		_, err := svc.AppendEntry(ctx, req)
		if err != nil {
			t.Fatalf("failed to append entry %d: %v", i, err)
		}
	}

	// Delete the second one
	journal, _ := svc.GetToday(ctx, "@personal")
	if len(journal.Entries) < 2 {
		t.Fatal("expected at least 2 entries")
	}
	entryToDelete := journal.Entries[1].ID
	if err := svc.DeleteEntry(ctx, "@personal", TodayDate(), entryToDelete); err != nil {
		t.Fatalf("failed to delete entry: %v", err)
	}

	// Get active entries only
	activeEntries, err := svc.GetActiveEntries(ctx, "@personal", TodayDate())
	if err != nil {
		t.Fatalf("failed to get active entries: %v", err)
	}

	if len(activeEntries) != 2 {
		t.Errorf("expected 2 active entries, got %d", len(activeEntries))
	}
}

func TestService_PromoteToDocument(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create entries
	entry1, _ := svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "First note to promote",
		Tags:         []string{"tag1"},
	})
	entry2, _ := svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Second note to promote",
		Tags:         []string{"tag2"},
	})

	req := PromoteRequest{
		SourceProject: "@personal",
		Date:          TodayDate(),
		EntryIDs:      []string{entry1.ID, entry2.ID},
		TargetProject: "@personal",
		Title:         "Promoted Notes",
		KeepOriginal:  false, // move
	}

	docPath, err := svc.PromoteToDocument(ctx, req)
	if err != nil {
		t.Fatalf("failed to promote: %v", err)
	}

	if docPath == "" {
		t.Error("expected non-empty document path")
	}
	if strings.Contains(docPath, "\\") {
		t.Fatalf("promoted document key must use forward slashes, got %q", docPath)
	}
	doc, err := document.NewFileManager(svc.vault).ReadFile(docPath)
	if err != nil {
		t.Fatalf("promoted document is not a valid document file: %v", err)
	}
	if !slices.Equal(doc.Meta.Tags, []string{"tag1", "tag2"}) {
		t.Errorf("expected promoted tags [tag1 tag2], got %v", doc.Meta.Tags)
	}

	// Verify entries are marked deleted (since KeepOriginal = false)
	journal, _ := svc.GetToday(ctx, "@personal")
	for _, e := range journal.Entries {
		if e.ID == entry1.ID || e.ID == entry2.ID {
			if !e.Deleted {
				t.Errorf("entry %s should be deleted after promote with KeepOriginal=false", e.ID)
			}
		}
	}
}

func TestService_PromoteToDocument_Copy(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	entry1, _ := svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Note to copy",
		Tags:         nil,
	})

	req := PromoteRequest{
		SourceProject: "@personal",
		Date:          TodayDate(),
		EntryIDs:      []string{entry1.ID},
		TargetProject: "@work",
		Title:         "Copied Note",
		KeepOriginal:  true, // copy
	}

	_, err := svc.PromoteToDocument(ctx, req)
	if err != nil {
		t.Fatalf("failed to promote: %v", err)
	}

	// Verify original is NOT deleted
	journal, _ := svc.GetToday(ctx, "@personal")
	for _, e := range journal.Entries {
		if e.ID == entry1.ID {
			if e.Deleted {
				t.Error("entry should NOT be deleted with KeepOriginal=true")
			}
		}
	}
}

func TestService_PromoteToDocument_WholeDay(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create multiple entries
	for i := 0; i < 3; i++ {
		_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
			ProjectAlias: "@personal",
			Content:      "Entry " + string(rune('A'+i)),
			Tags:         nil,
		})
	}

	// Promote whole day (empty EntryIDs)
	req := PromoteRequest{
		SourceProject: "@personal",
		Date:          TodayDate(),
		EntryIDs:      []string{}, // empty means whole day
		TargetProject: "@personal",
		Title:         "Whole Day Notes",
		KeepOriginal:  false,
	}

	_, err := svc.PromoteToDocument(ctx, req)
	if err != nil {
		t.Fatalf("failed to promote whole day: %v", err)
	}

	// All entries should be deleted
	journal, _ := svc.GetToday(ctx, "@personal")
	for _, e := range journal.Entries {
		if !e.Deleted {
			t.Errorf("entry %s should be deleted", e.ID)
		}
	}
}

func TestService_AppendEntry_DifferentProjects(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Add entries to different projects
	_, err := svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Personal note",
		Tags:         nil,
	})
	if err != nil {
		t.Fatalf("failed to append to @personal: %v", err)
	}

	_, err = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@work",
		Content:      "Work note",
		Tags:         nil,
	})
	if err != nil {
		t.Fatalf("failed to append to @work: %v", err)
	}

	// Verify they're in separate journals
	personal, _ := svc.GetToday(ctx, "@personal")
	work, _ := svc.GetToday(ctx, "@work")

	if len(personal.Entries) != 1 {
		t.Errorf("expected 1 personal entry, got %d", len(personal.Entries))
	}
	if len(work.Entries) != 1 {
		t.Errorf("expected 1 work entry, got %d", len(work.Entries))
	}

	if personal.Entries[0].Content != "Personal note" {
		t.Error("personal entry has wrong content")
	}
	if work.Entries[0].Content != "Work note" {
		t.Error("work entry has wrong content")
	}
}

func TestService_AppendEntry_WithSpecificDate(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	req := AppendEntryRequestWithDate{
		ProjectAlias: "@personal",
		Content:      "Backdated entry",
		Tags:         nil,
		Date:         "2026-01-15", // specific date
	}

	entry, err := svc.AppendEntryToDate(ctx, req)
	if err != nil {
		t.Fatalf("failed to append entry to date: %v", err)
	}

	if entry == nil {
		t.Fatal("expected non-nil entry")
	}

	// Verify it's on the correct date
	journal, err := svc.GetByDate(ctx, "@personal", "2026-01-15")
	if err != nil {
		t.Fatalf("failed to get by date: %v", err)
	}

	if len(journal.Entries) != 1 {
		t.Errorf("expected 1 entry, got %d", len(journal.Entries))
	}
}

func TestService_SearchEntries(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	// Create entries with searchable content
	_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Fix the authentication bug in the login module",
		Tags:         []string{"bug"},
	})
	_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Meeting notes from standup",
		Tags:         nil,
	})
	_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Research authentication providers",
		Tags:         []string{"research"},
	})

	// Search for "authentication"
	results, err := svc.SearchEntries(ctx, "@personal", "authentication", 10)
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}

	// Verify results contain "authentication"
	for _, r := range results {
		if !strings.Contains(strings.ToLower(r.Entry.Content), "authentication") {
			t.Errorf("result should contain 'authentication': %s", r.Entry.Content)
		}
	}
}

func TestService_SearchEntries_CaseInsensitive(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "BUG: Authentication Failed",
		Tags:         nil,
	})

	// Search with lowercase
	results, err := svc.SearchEntries(ctx, "@personal", "bug", 10)
	if err != nil {
		t.Fatalf("failed to search: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
}

func TestService_SearchEntries_EmptyQuery(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	results, err := svc.SearchEntries(ctx, "@personal", "", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results for empty query, got %d", len(results))
	}
}

func TestService_SearchEntries_NoResults(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	_, _ = svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Some random note",
		Tags:         nil,
	})

	results, err := svc.SearchEntries(ctx, "@personal", "xyznonexistent", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestService_SearchEntries_ExcludesDeleted(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	entry, _ := svc.AppendEntry(ctx, AppendEntryRequest{
		ProjectAlias: "@personal",
		Content:      "Searchable content here",
		Tags:         nil,
	})

	// Delete the entry
	_ = svc.DeleteEntry(ctx, "@personal", TodayDate(), entry.ID)

	// Search should not find deleted entry
	results, err := svc.SearchEntries(ctx, "@personal", "searchable", 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results (deleted should be excluded), got %d", len(results))
	}
}

func TestService_ListAllDates(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	seed := []struct{ project, date string }{
		{"@aa", "2026-01-01"},
		{"@aa", "2026-03-01"},
		{"@bb", "2026-03-01"},
		{"@bb", "2026-02-01"},
	}
	for _, s := range seed {
		if _, err := svc.AppendEntryToDate(ctx, AppendEntryRequestWithDate{
			ProjectAlias: s.project,
			Content:      "entry " + s.date,
			Date:         s.date,
		}); err != nil {
			t.Fatalf("append %s/%s: %v", s.project, s.date, err)
		}
	}

	want := []string{"2026-03-01", "2026-02-01", "2026-01-01"}
	for i := 0; i < 20; i++ {
		got, err := svc.ListAllDates(ctx)
		if err != nil {
			t.Fatalf("ListAllDates: %v", err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("call %d: got %v, want %v", i, got, want)
		}
	}
}

func TestService_UpdateEntry_DeletedEntryRejected(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	entry, err := svc.AppendEntry(ctx, AppendEntryRequest{ProjectAlias: "@personal", Content: "Original"})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if err := svc.DeleteEntry(ctx, "@personal", TodayDate(), entry.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}

	_, err = svc.UpdateEntry(ctx, UpdateEntryRequest{
		ProjectAlias: "@personal",
		Date:         TodayDate(),
		EntryID:      entry.ID,
		Content:      "Edited after delete",
	})
	if err == nil {
		t.Fatal("expected error updating a deleted entry")
	}

	file, err := svc.GetByDate(ctx, "@personal", TodayDate())
	if err != nil {
		t.Fatalf("get by date: %v", err)
	}
	got := file.GetEntry(entry.ID)
	if got == nil {
		t.Fatal("deleted entry missing from file")
	}
	if !got.Deleted || got.Content != "Original" {
		t.Errorf("entry changed on disk: deleted=%v content=%q", got.Deleted, got.Content)
	}
}

func TestCreateSnippet_LowercaseChangesByteLength(t *testing.T) {
	result := createSnippet(strings.Repeat("Ⱥ", 200)+" needle tail", "needle", 100)
	if !strings.Contains(result, "needle") {
		t.Errorf("snippet missing match: %q", result)
	}
	if !utf8.ValidString(result) {
		t.Errorf("snippet is not valid UTF-8: %q", result)
	}
}

func TestCreateSnippet_NoMatchTruncatesOnRuneBoundary(t *testing.T) {
	result := createSnippet(strings.Repeat("Ⱥ", 200), "needle", 101)
	if !utf8.ValidString(result) {
		t.Errorf("snippet is not valid UTF-8: %q", result)
	}
}

func TestService_RestoreEntry_NotDeletedReturnsError(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)

	ctx := context.Background()

	entry, err := svc.AppendEntry(ctx, AppendEntryRequest{ProjectAlias: "@personal", Content: "Live entry"})
	if err != nil {
		t.Fatalf("append: %v", err)
	}

	err = svc.RestoreEntry(ctx, "@personal", TodayDate(), entry.ID)
	if err == nil || !strings.Contains(err.Error(), "entry not deleted") {
		t.Fatalf("expected 'entry not deleted' error, got %v", err)
	}

	file, err := svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("get today: %v", err)
	}
	if len(file.Entries) != 1 || file.Entries[0].Deleted {
		t.Errorf("on-disk entries changed: %+v", file.Entries)
	}
}

func TestService_PromoteToDocument_SaveFailureKeepsEntries(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)
	ctx := context.Background()

	entry, err := svc.AppendEntry(ctx, AppendEntryRequest{ProjectAlias: "@personal", Content: "keep me"})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	svc.SetDocumentSaver(failingSaver{err: errors.New("invalid tag")})

	_, err = svc.PromoteToDocument(ctx, PromoteRequest{
		SourceProject: "@personal",
		Date:          TodayDate(),
		EntryIDs:      []string{entry.ID},
		TargetProject: "@personal",
		Title:         "Promoted",
		KeepOriginal:  false,
	})
	if err == nil {
		t.Fatal("expected promote to fail when the document save fails")
	}

	journal, err := svc.GetToday(ctx, "@personal")
	if err != nil {
		t.Fatalf("get today: %v", err)
	}
	if len(journal.Entries) != 1 || journal.Entries[0].Deleted {
		t.Fatalf("source entry must survive a failed promote, got %+v", journal.Entries)
	}
}

func TestService_EntryTagsUseDocumentTagRules(t *testing.T) {
	svc, tmpDir := setupTestService(t)
	defer cleanupTestService(tmpDir)
	ctx := context.Background()

	if _, err := svc.AppendEntry(ctx, AppendEntryRequest{ProjectAlias: "@personal", Content: "x", Tags: []string{"has space"}}); err == nil {
		t.Error("AppendEntry must reject a tag the document rules reject")
	}

	entry, err := svc.AppendEntry(ctx, AppendEntryRequest{ProjectAlias: "@personal", Content: "x", Tags: []string{"ok"}})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	_, err = svc.UpdateEntry(ctx, UpdateEntryRequest{
		ProjectAlias: "@personal",
		Date:         TodayDate(),
		EntryID:      entry.ID,
		Content:      "x",
		Tags:         []string{"café"},
	})
	if err == nil {
		t.Error("UpdateEntry must reject a tag the document rules reject")
	}
}
