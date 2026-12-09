// Package server собирает HTTP-приложение: API по контракту OpenAPI
// и раздачу статики фронтенда.
package server

import (
	"encoding/json"
	"net/http"

	"github.com/AntonUpro/ai-for-developers-project-386/backend/internal/api"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
)

// Server реализует api.ServerInterface, сгенерированный из api/openapi/openapi.yaml.
type Server struct{}

// Health отвечает на GET /api/health.
func (Server) Health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(api.Health{Status: "ok"})
}

// New монтирует API под /api (с валидацией запросов по OpenAPI-спецификации),
// все прочие пути обслуживает SPA-раздача из staticDir.
func New(staticDir string) (http.Handler, error) {
	spec, err := api.GetSpec()
	if err != nil {
		return nil, err
	}

	// StripPrefix приводит путь запроса к виду спецификации (/health),
	// чтобы валидатор и сгенерированные маршруты работали с ней напрямую.
	apiHandler := nethttpmiddleware.OapiRequestValidator(spec)(api.Handler(Server{}))

	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	r.Mount("/api", http.StripPrefix("/api", apiHandler))

	spa := newSPAHandler(staticDir)
	r.Get("/", spa)
	r.NotFound(spa)

	return r, nil
}
