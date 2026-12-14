package database_test

import (
	"context"
	"testing"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/database"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
)

func TestOpenRejectsEmptyURL(t *testing.T) {
	t.Parallel()

	if _, err := database.Open(context.Background(), ""); err == nil {
		t.Fatal("Open() error = nil, want error for empty DATABASE_URL")
	}
}

func TestMigrateCreatesEmptyEventTypesTable(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	ctx := context.Background()

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM event_types").Scan(&count); err != nil {
		t.Fatalf("query migrated event_types: %v", err)
	}
	if count != 0 {
		t.Fatalf("event_types rows = %d, want 0: migrations must not seed data", count)
	}
}
