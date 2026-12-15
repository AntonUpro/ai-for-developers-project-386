package store_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBookingsMigrationCreatesGeneratedHalfOpenRange(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	insertBooking(t, pool, "consultation-30", "2026-06-15T07:00:00Z", "2026-06-15T07:30:00Z")

	var (
		lower    time.Time
		upper    time.Time
		lowerInc bool
		upperInc bool
	)
	err := pool.QueryRow(context.Background(), `
		SELECT lower(time_range), upper(time_range), lower_inc(time_range), upper_inc(time_range)
		FROM bookings
	`).Scan(&lower, &upper, &lowerInc, &upperInc)
	if err != nil {
		t.Fatalf("query generated time_range: %v", err)
	}
	if !lower.Equal(time.Date(2026, time.June, 15, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("range lower = %s, want 2026-06-15T07:00:00Z", lower)
	}
	if !upper.Equal(time.Date(2026, time.June, 15, 7, 30, 0, 0, time.UTC)) {
		t.Fatalf("range upper = %s, want 2026-06-15T07:30:00Z", upper)
	}
	if !lowerInc || upperInc {
		t.Fatalf("range bounds = [%v, %v), want [)", lowerInc, upperInc)
	}
}

func TestBookingsConstraints(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	seedEventType(t, pool, "deep-60")

	tests := []struct {
		name       string
		eventType  string
		guestName  string
		guestEmail string
		startAt    string
		endAt      string
		wantCode   string
	}{
		{
			name:       "empty interval",
			eventType:  "consultation-30",
			guestName:  "Гость",
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:00:00Z",
			wantCode:   "23514",
		},
		{
			name:       "negative interval",
			eventType:  "consultation-30",
			guestName:  "Гость",
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T08:00:00Z",
			endAt:      "2026-06-15T07:00:00Z",
			wantCode:   "23514",
		},
		{
			name:       "untrimmed guest name",
			eventType:  "consultation-30",
			guestName:  " Гость",
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23514",
		},
		{
			name:       "empty guest name",
			eventType:  "consultation-30",
			guestName:  "",
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23514",
		},
		{
			name:       "too long guest name",
			eventType:  "consultation-30",
			guestName:  strings.Repeat("я", 101),
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23514",
		},
		{
			name:       "untrimmed email",
			eventType:  "consultation-30",
			guestName:  "Гость",
			guestEmail: " guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23514",
		},
		{
			name:       "too long email",
			eventType:  "consultation-30",
			guestName:  "Гость",
			guestEmail: strings.Repeat("a", 243) + "@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23514",
		},
		{
			name:       "unknown event type",
			eventType:  "missing-type",
			guestName:  "Гость",
			guestEmail: "guest@example.com",
			startAt:    "2026-06-15T07:00:00Z",
			endAt:      "2026-06-15T07:30:00Z",
			wantCode:   "23503",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			_, err := insertBookingRaw(pool, tt.eventType, tt.guestName, tt.guestEmail, tt.startAt, tt.endAt)
			if err == nil {
				t.Fatalf("insert succeeded, want SQLSTATE %s", tt.wantCode)
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tt.wantCode {
				t.Fatalf("error = %v, want SQLSTATE %s", err, tt.wantCode)
			}
		})
	}

	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 0 {
		t.Fatalf("bookings count = %d, want 0", count)
	}
}

func TestBookingsNoOverlapAcrossEventTypesAndAdjacency(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	seedEventType(t, pool, "deep-60")
	insertBooking(t, pool, "consultation-30", "2026-06-15T07:00:00Z", "2026-06-15T07:30:00Z")

	overlapping := []struct {
		name      string
		eventType string
		startAt   string
		endAt     string
	}{
		{name: "same event type", eventType: "consultation-30", startAt: "2026-06-15T07:15:00Z", endAt: "2026-06-15T07:45:00Z"},
		{name: "different event type", eventType: "deep-60", startAt: "2026-06-15T07:15:00Z", endAt: "2026-06-15T08:15:00Z"},
		{name: "contains existing", eventType: "deep-60", startAt: "2026-06-15T06:30:00Z", endAt: "2026-06-15T08:00:00Z"},
	}

	for _, tt := range overlapping {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			_, err := insertBookingRaw(pool, tt.eventType, "Гость", "guest@example.com", tt.startAt, tt.endAt)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23P01" || pgErr.ConstraintName != "bookings_no_overlap" {
				t.Fatalf("error = %v, want 23P01 bookings_no_overlap", err)
			}
		})
	}

	adjacent := []struct {
		name      string
		eventType string
		startAt   string
		endAt     string
	}{
		{name: "before same event type", eventType: "consultation-30", startAt: "2026-06-15T06:30:00Z", endAt: "2026-06-15T07:00:00Z"},
		{name: "after different event type", eventType: "deep-60", startAt: "2026-06-15T07:30:00Z", endAt: "2026-06-15T08:30:00Z"},
	}
	for _, tt := range adjacent {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			if _, err := insertBookingRaw(pool, tt.eventType, "Гость", "guest@example.com", tt.startAt, tt.endAt); err != nil {
				t.Fatalf("adjacent insert failed: %v", err)
			}
		})
	}
}

func TestWaitingInsertRejectedAfterCommit(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	seedEventType(t, pool, "deep-60")
	ctx := context.Background()

	tx1, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatalf("begin first transaction: %v", err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()
	insertBookingTx(t, tx1, "consultation-30", "2026-06-15T07:00:00Z", "2026-06-15T07:30:00Z")

	tx2, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatalf("begin second transaction: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()

	result := make(chan error, 1)
	go func() {
		_, err := tx2.Exec(ctx, `
			INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
			VALUES ('deep-60', 'Гость', 'guest@example.com', $1, $2)
		`, time.Date(2026, time.June, 15, 6, 30, 0, 0, time.UTC), time.Date(2026, time.June, 15, 7, 30, 0, 0, time.UTC))
		result <- err
	}()

	waitForBlockedInsert(t, pool)

	if err := tx1.Commit(ctx); err != nil {
		t.Fatalf("commit first transaction: %v", err)
	}

	err = <-result
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" || pgErr.ConstraintName != "bookings_no_overlap" {
		t.Fatalf("waiting insert error = %v, want 23P01 bookings_no_overlap", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 1 {
		t.Fatalf("bookings count = %d, want 1", count)
	}
}

func TestWaitingInsertSucceedsAfterRollback(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	seedEventType(t, pool, "deep-60")
	ctx := context.Background()

	tx1, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatalf("begin first transaction: %v", err)
	}
	defer func() { _ = tx1.Rollback(ctx) }()
	insertBookingTx(t, tx1, "consultation-30", "2026-06-15T07:00:00Z", "2026-06-15T07:30:00Z")

	tx2, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		t.Fatalf("begin second transaction: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()

	result := make(chan error, 1)
	go func() {
		_, err := tx2.Exec(ctx, `
			INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
			VALUES ('deep-60', 'Гость', 'guest@example.com', $1, $2)
		`, time.Date(2026, time.June, 15, 6, 30, 0, 0, time.UTC), time.Date(2026, time.June, 15, 7, 30, 0, 0, time.UTC))
		result <- err
	}()

	waitForBlockedInsert(t, pool)

	if err := tx1.Rollback(ctx); err != nil {
		t.Fatalf("rollback first transaction: %v", err)
	}
	if err := <-result; err != nil {
		t.Fatalf("waiting insert after rollback failed: %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatalf("commit second transaction: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 1 {
		t.Fatalf("bookings count = %d, want 1", count)
	}
}

func TestConcurrentInsertsAllowExactlyOneWinner(t *testing.T) {
	t.Parallel()

	pool := testdb.New(t)
	seedEventType(t, pool, "consultation-30")
	seedEventType(t, pool, "deep-60")
	ctx := context.Background()

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, eventTypeID := range []string{"consultation-30", "deep-60"} {
		eventTypeID := eventTypeID
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
			if err != nil {
				results <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()

			<-start
			_, err = tx.Exec(ctx, `
				INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
				VALUES ($1, 'Гость', 'guest@example.com', $2, $3)
			`, eventTypeID,
				time.Date(2026, time.June, 15, 7, 0, 0, 0, time.UTC),
				time.Date(2026, time.June, 15, 7, 30, 0, 0, time.UTC),
			)
			if err != nil {
				results <- err
				return
			}
			results <- tx.Commit(ctx)
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var successes int
	for err := range results {
		if err == nil {
			successes++
			continue
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "23P01" && pgErr.Code != "40P01") {
			t.Fatalf("concurrent insert error = %v, want 23P01 or 40P01", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful inserts = %d, want exactly 1", successes)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM bookings").Scan(&count); err != nil {
		t.Fatalf("count bookings: %v", err)
	}
	if count != 1 {
		t.Fatalf("bookings count = %d, want 1", count)
	}
}

func seedEventType(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO event_types (id, name, description, duration_minutes)
		VALUES ($1, $2, NULL, 30)
		ON CONFLICT (id) DO NOTHING
	`, id, id)
	if err != nil {
		t.Fatalf("seed event type %q: %v", id, err)
	}
}

func insertBookingRaw(pool *pgxpool.Pool, eventTypeID, guestName, guestEmail, startAt, endAt string) (pgconn.CommandTag, error) {
	start := mustParseRFC3339(startAt)
	end := mustParseRFC3339(endAt)
	return pool.Exec(context.Background(), `
		INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
		VALUES ($1, $2, $3, $4, $5)
	`, eventTypeID, guestName, guestEmail, start, end)
}

func insertBooking(t *testing.T, pool *pgxpool.Pool, eventTypeID, startAt, endAt string) {
	t.Helper()
	if _, err := insertBookingRaw(pool, eventTypeID, "Гость", "guest@example.com", startAt, endAt); err != nil {
		t.Fatalf("insert booking: %v", err)
	}
}

func insertBookingTx(t *testing.T, tx pgx.Tx, eventTypeID, startAt, endAt string) {
	t.Helper()
	start, err := time.Parse(time.RFC3339, startAt)
	if err != nil {
		t.Fatalf("parse startAt: %v", err)
	}
	end, err := time.Parse(time.RFC3339, endAt)
	if err != nil {
		t.Fatalf("parse endAt: %v", err)
	}
	if _, err := tx.Exec(context.Background(), `
		INSERT INTO bookings (event_type_id, guest_name, guest_email, start_at, end_at)
		VALUES ($1, 'Гость', 'guest@example.com', $2, $3)
	`, eventTypeID, start, end); err != nil {
		t.Fatalf("insert booking in transaction: %v", err)
	}
}

func mustParseRFC3339(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func waitForBlockedInsert(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		err := pool.QueryRow(context.Background(), `
			SELECT count(*)
			FROM pg_stat_activity
			WHERE wait_event_type = 'Lock'
				AND query ILIKE '%INSERT INTO bookings%'
				AND pid <> pg_backend_pid()
		`).Scan(&count)
		if err != nil {
			t.Fatalf("inspect pg_stat_activity: %v", err)
		}
		if count > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("waiting insert did not block")
}
