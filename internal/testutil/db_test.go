package testutil

import "testing"

func TestSub(t *testing.T) {
	t.Run("ab", func(t *testing.T) {
		database := SetupTestDB(t)
		defer CleanupTestDB(t, database)

		var count int
		if err := database.QueryRow("SELECT COUNT(*) FROM project").Scan(&count); err != nil {
			t.Fatalf("query project table: %v", err)
		}
	})
}
