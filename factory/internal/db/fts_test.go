package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"agentforge/factory/internal/db"
)

func TestDB_FTS5KnowledgeIndexAndSearch(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "fts_test.db")

	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("Open db failed: %v", err)
	}
	defer database.Close()

	items := []*db.KnowledgeItem{
		{
			ItemID:   "invariant-auth-goroutine",
			ItemType: "invariant",
			Title:    "Goroutine Leak Rule in Auth",
			Triggers: "goroutine leak auth goleak timeout",
			Content:  "When modifying pkg/auth, always inject goleak.VerifyNone(t) into unit tests to detect leaking listeners.",
		},
		{
			ItemID:   "skill-fix-jwt-ttl",
			ItemType: "skill",
			Title:    "Procedure to debug JWT Token Expiration",
			Triggers: "jwt ttl token expiration 401 claim",
			Content:  "1. Verify token expiration claim exp. 2. Ensure clock skew threshold is 60s. 3. Re-issue refresh token on expiry.",
		},
		{
			ItemID:   "trajectory-sql-migration",
			ItemType: "trajectory",
			Title:    "Add SQLite WAL Migration",
			Triggers: "sqlite wal pragma schema migration",
			Content:  "Executed sqlite pragma journal_mode=WAL and added index on tasks status. Ran verify.sh successfully.",
		},
	}

	// 1. Index items
	for _, it := range items {
		if err := database.IndexKnowledgeItem(ctx, it); err != nil {
			t.Fatalf("IndexKnowledgeItem failed for %s: %v", it.ItemID, err)
		}
	}

	// 2. Search query for "jwt OR expiration"
	results, err := database.SearchKnowledge(ctx, "jwt OR expiration", 5)
	if err != nil {
		t.Fatalf("SearchKnowledge failed: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("expected at least 1 result for 'jwt OR expiration', got 0")
	}
	if results[0].ItemID != "skill-fix-jwt-ttl" {
		t.Errorf("expected top result 'skill-fix-jwt-ttl', got %q", results[0].ItemID)
	}
	if results[0].Snippet == "" {
		t.Error("expected non-empty snippet in search result")
	}

	// 3. Search query for "goleak"
	results2, err := database.SearchKnowledge(ctx, "goleak", 5)
	if err != nil {
		t.Fatalf("SearchKnowledge 'goleak' failed: %v", err)
	}
	if len(results2) == 0 || results2[0].ItemID != "invariant-auth-goroutine" {
		t.Errorf("expected 'invariant-auth-goroutine', got %+v", results2)
	}

	// 4. Test query sanitization for special FTS characters
	results3, err := database.SearchKnowledge(ctx, "jwt* \"OR\" bad(query)!", 5)
	if err != nil {
		t.Fatalf("SearchKnowledge with special chars should sanitize, got error: %v", err)
	}
	_ = results3

	// 5. Delete knowledge item
	if err := database.DeleteKnowledgeItem(ctx, "skill-fix-jwt-ttl"); err != nil {
		t.Fatalf("DeleteKnowledgeItem failed: %v", err)
	}
	resultsAfterDelete, err := database.SearchKnowledge(ctx, "jwt", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(resultsAfterDelete) != 0 {
		t.Errorf("expected 0 results for deleted item, got %d", len(resultsAfterDelete))
	}
}
