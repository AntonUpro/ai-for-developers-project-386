// Package testdb готовит изолированную схему в тестовой PostgreSQL и
// применяет к ней миграции приложения.
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultTestDatabaseURL = "postgres://calendar:calendar@localhost:5432/calendar_test?sslmode=disable"

var schemaSequence atomic.Uint64

// New создаёт отдельную схему в calendar_test, применяет миграции и удаляет
// схему после завершения теста.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()
	databaseURL := testDatabaseURL()
	schema := fmt.Sprintf("test_%d_%d", os.Getpid(), schemaSequence.Add(1))
	schemaIdentifier := pgx.Identifier{schema}.Sanitize()

	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Fatalf("ping test postgres at %s: %v; run `docker compose up --wait postgres`", databaseURL, err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schemaIdentifier); err != nil {
		admin.Close()
		t.Fatalf("create test schema: %v", err)
	}

	t.Cleanup(func() {
		dropPool, err := pgxpool.New(context.Background(), databaseURL)
		if err != nil {
			t.Errorf("connect postgres for cleanup: %v", err)
			return
		}
		defer dropPool.Close()
		if _, err := dropPool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schemaIdentifier+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		admin.Close()
		t.Fatalf("parse test postgres config: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		admin.Close()
		t.Fatalf("create test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := database.Migrate(ctx, pool); err != nil {
		admin.Close()
		t.Fatalf("migrate test schema: %v", err)
	}

	admin.Close()
	return pool
}

func testDatabaseURL() string {
	if value := os.Getenv("TEST_DATABASE_URL"); value != "" {
		return value
	}
	if base := os.Getenv("DATABASE_URL"); base != "" {
		parsed, err := url.Parse(base)
		if err == nil && parsed.Scheme != "" && parsed.Host != "" {
			parsed.Path = "/calendar_test"
			return parsed.String()
		}
	}
	return defaultTestDatabaseURL
}
