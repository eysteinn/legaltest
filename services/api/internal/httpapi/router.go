package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/eysteinn/legal/api/internal/config"
	"github.com/eysteinn/legal/api/internal/handler"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NewRouter builds the HTTP handler tree for the API.
func NewRouter(cfg config.Config, mh *handler.MatterHandlers) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		AllowCredentials: true,
	}))

	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service": "legal-api",
			"links": map[string]string{
				"health": "GET /health",
				"v1":     "POST /v1/matters, GET /v1/matters/{id}, GET /v1/matters/{id}/matches, POST /v1/search, GET /v1/opinions/{id}",
			},
		})
	})

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"env":    cfg.Env,
		})
	})

	r.Route("/v1", func(r chi.Router) {
		r.Post("/matters", mh.CreateMatter)
		r.Get("/matters/{matterID}/matches", mh.ListMatches)
		r.Get("/matters/{matterID}", mh.GetMatter)
		r.Get("/opinions/{opinionID}", mh.GetOpinion)
		r.Post("/search", mh.Search)
	})

	return r
}
