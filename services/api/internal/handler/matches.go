package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/eysteinn/legal/api/internal/store"
	"github.com/go-chi/chi/v5"
)

// ListMatches GET /v1/matters/{matterID}/matches
func (h *MatterHandlers) ListMatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := chi.URLParam(r, "matterID")
	if id == "" {
		http.Error(w, "missing matter id", http.StatusBadRequest)
		return
	}
	list, err := store.ListMatchesForMatter(r.Context(), h.DB, id)
	if err != nil {
		if strings.Contains(err.Error(), "invalid matter id") {
			http.Error(w, "invalid matter id", http.StatusBadRequest)
			return
		}
		http.Error(w, "could not load matches", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"matter_id": id, "matches": list})
}

// GetOpinion GET /v1/opinions/{opinionID}
func (h *MatterHandlers) GetOpinion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	idStr := chi.URLParam(r, "opinionID")
	oid, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid opinion id", http.StatusBadRequest)
		return
	}
	op, err := store.GetOpinion(r.Context(), h.DB, oid)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(op)
}
