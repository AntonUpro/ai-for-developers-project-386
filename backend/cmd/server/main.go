package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/database"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/server"
	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/store"
)

func main() {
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

	ctx := context.Background()
	pool, err := database.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	handler, err := server.New(staticDir, store.New(pool))
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	log.Printf("listening on :%s, static dir: %s", port, staticDir)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}
