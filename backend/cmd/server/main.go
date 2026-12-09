package main

import (
	"log"
	"net/http"
	"os"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/server"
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

	handler, err := server.New(staticDir)
	if err != nil {
		log.Fatalf("init server: %v", err)
	}

	log.Printf("listening on :%s, static dir: %s", port, staticDir)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}
