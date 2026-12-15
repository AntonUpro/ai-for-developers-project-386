package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/calendar"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/database"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/server"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
)

func main() {
	availability, err := calendar.LoadAvailability(os.Getenv("OWNER_AVAILABILITY_JSON"))
	if err != nil {
		log.Fatalf("invalid OWNER_AVAILABILITY_JSON: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "frontend/dist"
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	// TEST_FIXED_NOW позволяет browser-тестам зафиксировать момент времени.
	// В production переменная не задаётся и используются системные часы.
	var clock calendar.Clock = calendar.SystemClock{}
	if fixed := os.Getenv("TEST_FIXED_NOW"); fixed != "" {
		parsed, err := time.Parse(time.RFC3339, fixed)
		if err != nil {
			log.Fatalf("invalid TEST_FIXED_NOW: %v", err)
		}
		clock = fixedClock{now: parsed}
	}

	ctx := context.Background()
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	bookings := store.NewBookings(pool)
	handler, err := server.New(staticDir, server.Deps{
		EventTypes:      store.New(pool),
		BookedIntervals: bookings,
		Bookings:        bookings,
		Schedule:        calendar.NewSchedule(availability),
		Clock:           clock,
	})
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	log.Printf("listening on :%s, static dir: %s", port, staticDir)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}
