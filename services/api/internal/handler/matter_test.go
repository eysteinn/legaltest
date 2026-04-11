package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateMatter_RejectsUnsupportedState(t *testing.T) {
	h := &MatterHandlers{}
	body := map[string]any{
		"state": "NY", "issue_type": "eviction", "narrative": "test", "role": "tenant",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/matters", bytes.NewReader(b))
	w := httptest.NewRecorder()
	h.CreateMatter(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
