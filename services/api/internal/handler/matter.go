package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/eysteinn/legal/api/internal/matter"
	"github.com/eysteinn/legal/api/internal/search"
	"github.com/eysteinn/legal/api/internal/store"
	"github.com/go-chi/chi/v5"
)

// MatterHandlers exposes HTTP handlers for matters and search.
type MatterHandlers struct {
	Store     *store.MatterStore
	SearchSvc *search.Service
	DB        *sql.DB
}

// NewMatterHandlers wires persistence, search, and direct DB access for corpus reads.
func NewMatterHandlers(st *store.MatterStore, svc *search.Service, db *sql.DB) *MatterHandlers {
	return &MatterHandlers{Store: st, SearchSvc: svc, DB: db}
}

type createMatterRequest struct {
	State        string      `json:"state"`
	PropertyType string      `json:"property_type,omitempty"`
	IssueType    string      `json:"issue_type"`
	Narrative    string      `json:"narrative"`
	Role         matter.Role `json:"role"`
}

// CreateMatter POST /v1/matters
func (h *MatterHandlers) CreateMatter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req createMatterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.State == "" || req.IssueType == "" || req.Narrative == "" {
		http.Error(w, "state, issue_type, and narrative are required", http.StatusBadRequest)
		return
	}
	if req.Role != matter.RoleLandlord && req.Role != matter.RoleTenant {
		http.Error(w, "role must be landlord or tenant", http.StatusBadRequest)
		return
	}
	req.State = strings.ToUpper(strings.TrimSpace(req.State))
	if req.State != "TX" && req.State != "FL" && req.State != "CA" {
		http.Error(w, "state must be TX, FL, or CA", http.StatusBadRequest)
		return
	}
	m := matter.QueryMatter{
		State:        req.State,
		PropertyType: req.PropertyType,
		IssueType:    req.IssueType,
		Narrative:    req.Narrative,
		Role:         req.Role,
	}
	out, err := h.Store.InsertMatter(r.Context(), m)
	if err != nil {
		http.Error(w, "could not save matter", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(out)
}

// GetMatter GET /v1/matters/{matterID}
func (h *MatterHandlers) GetMatter(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "matterID")
	if id == "" {
		http.Error(w, "missing matter id", http.StatusBadRequest)
		return
	}
	m, err := h.Store.GetMatter(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m)
}

type searchRequest struct {
	MatterID string `json:"matter_id"`
}

// SearchResponse is returned by POST /v1/search.
type SearchResponse struct {
	MatterID      string               `json:"matter_id"`
	Status        string               `json:"status"`
	ExpandedTerms string               `json:"expanded_terms,omitempty"`
	Matches       []matter.MatchResult `json:"matches"`
	RiskSummary   string               `json:"risk_summary,omitempty"`
	Checklist     []string             `json:"checklist,omitempty"`
	Disclaimers   []string             `json:"disclaimers,omitempty"`
}

// Search POST /v1/search
func (h *MatterHandlers) Search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req searchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.MatterID == "" {
		http.Error(w, "matter_id is required", http.StatusBadRequest)
		return
	}
	expanded, matches, enriched, err := h.SearchSvc.RunSearch(r.Context(), req.MatterID)
	if err != nil {
		code := http.StatusBadRequest
		if strings.Contains(err.Error(), "not found") {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	resp := SearchResponse{
		MatterID:      req.MatterID,
		Status:        "ok",
		ExpandedTerms: expanded,
		Matches:       matches,
	}
	if enriched != nil {
		resp.RiskSummary = enriched.RiskSummary
		resp.Checklist = enriched.Checklist
		resp.Disclaimers = enriched.Disclaimers
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
