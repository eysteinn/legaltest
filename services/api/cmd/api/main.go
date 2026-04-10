package main

import (
	"log"
	"net/http"
	"os"

	"github.com/eysteinn/legal/api/internal/config"
	"github.com/eysteinn/legal/api/internal/handler"
	"github.com/eysteinn/legal/api/internal/httpapi"
	"github.com/eysteinn/legal/api/internal/llm"
	"github.com/eysteinn/legal/api/internal/search"
	"github.com/eysteinn/legal/api/internal/store"
)

func main() {
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := store.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	if err := store.Migrate(db); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	matterStore := &store.MatterStore{DB: db}
	llmClient := llm.New(cfg.OpenAIAPIKey, cfg.OpenAIModel)
	searchSvc := &search.Service{DB: db, LLM: llmClient}

	h := httpapi.NewRouter(cfg, handler.NewMatterHandlers(matterStore, searchSvc))

	log.Printf("api listening on %s (env=%s)", cfg.HTTPAddr, cfg.Env)
	if err := http.ListenAndServe(cfg.HTTPAddr, h); err != nil {
		log.Printf("server error: %v", err)
		os.Exit(1)
	}
}
