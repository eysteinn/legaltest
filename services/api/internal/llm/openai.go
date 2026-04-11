package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"unicode"

	"github.com/eysteinn/legal/api/internal/matter"
	openai "github.com/sashabaranov/go-openai"
)

var wordCleaner = regexp.MustCompile(`[^a-zA-Z0-9]+`)

// stripMarkdownCodeFence removes optional ``` or ```json ... ``` wrappers.
func stripMarkdownCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimPrefix(strings.TrimLeft(s, "\n"), "json")
	s = strings.TrimLeft(s, "\r\n")
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// extractJSONObject returns the substring from the first '{' through its matching '}',
// so markdown or prose around the JSON still parses. Empty if truncated / no object.
func extractJSONObject(s string) string {
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escape := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inString {
			if escape {
				escape = false
				continue
			}
			if c == '\\' {
				escape = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// Client wraps OpenAI Chat Completions for query expansion and result enrichment.
type Client struct {
	api   *openai.Client
	model string
}

// New creates an LLM client. apiKey must be non-empty for live calls.
func New(apiKey, model string) *Client {
	if model == "" {
		model = "gpt-4o-mini"
	}
	var c *openai.Client
	if apiKey != "" {
		c = openai.NewClient(apiKey)
	}
	return &Client{api: c, model: model}
}

// FallbackTerms builds a simple OR-style keyword string when OpenAI is unavailable (local dev / tests).
func FallbackTerms(narrative, issueType string) string {
	var b strings.Builder
	b.WriteString(issueType)
	b.WriteByte(' ')
	for _, w := range strings.Fields(narrative) {
		w = strings.TrimFunc(strings.ToLower(w), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		if len(w) < 3 {
			continue
		}
		w = wordCleaner.ReplaceAllString(w, "")
		if len(w) < 3 {
			continue
		}
		if b.Len() > 400 {
			break
		}
		b.WriteString(w)
		b.WriteByte(' ')
	}
	return strings.TrimSpace(b.String())
}

// ExpandSearchTerms turns a plain-English narrative into keyword/phrase text suitable for Postgres FTS.
func (c *Client) ExpandSearchTerms(ctx context.Context, narrative, issueType string) (string, error) {
	if c.api == nil {
		log.Print("llm: WARNING: OpenAI client not configured (set OPENAI_API_KEY); using lexical FallbackTerms for search expansion instead of the model — retrieval quality may be lower")
		return FallbackTerms(narrative, issueType), nil
	}
	prompt := fmt.Sprintf(`Issue type: %s.

User description:
%s

Produce search terms that would match relevant landlord–tenant court opinions (eviction, retaliation, habitability, repairs, rent, notices, etc.). Do not invent facts. About 40 words or fewer in the search_terms field.`, issueType, narrative)

	expandSchema := expandSearchTermsSchema()
	resp, err := c.api.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{Role: "system", Content: "You fill search_terms for the given schema."},
			{Role: "user", Content: prompt},
		},
		// Reasoning models count hidden/reasoning tokens toward the cap; a small limit yields empty content.
		MaxCompletionTokens: 8192,
		ResponseFormat: &openai.ChatCompletionResponseFormat{
			Type: openai.ChatCompletionResponseFormatTypeJSONSchema,
			JSONSchema: &openai.ChatCompletionResponseFormatJSONSchema{
				Name:   "expand_search_terms",
				Schema: expandSchema,
				Strict: true,
			},
		},
	})
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("openai: empty completion")
	}
	choice := resp.Choices[0]
	raw := strings.TrimSpace(choice.Message.Content)
	if refusal := strings.TrimSpace(choice.Message.Refusal); raw == "" && refusal != "" {
		return "", fmt.Errorf("openai refusal on query expansion: %s", refusal)
	}
	if raw == "" {
		log.Printf("llm: WARNING: query expansion empty content (finish_reason=%s); using FallbackTerms", choice.FinishReason)
		return FallbackTerms(narrative, issueType), nil
	}
	var parsed struct {
		SearchTerms string `json:"search_terms"`
	}
	payload := stripMarkdownCodeFence(raw)
	if obj := extractJSONObject(payload); obj != "" {
		payload = obj
	}
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		const preview = 240
		snippet := payload
		if len(snippet) > preview {
			snippet = snippet[:preview] + "…"
		}
		log.Printf("llm: WARNING: query expansion JSON parse failed (finish_reason=%s, len=%d): %v snippet=%q; using FallbackTerms",
			choice.FinishReason, len(payload), err, snippet)
		return FallbackTerms(narrative, issueType), nil
	}
	out := strings.TrimSpace(parsed.SearchTerms)
	if out == "" {
		log.Print("llm: WARNING: query expansion returned empty search_terms; using FallbackTerms")
		return FallbackTerms(narrative, issueType), nil
	}
	return out, nil
}

// Candidate is minimal case context sent to the model for enrichment.
type Candidate struct {
	OpinionID   int64  `json:"opinion_id"`
	CaseName    string `json:"case_name"`
	Court       string `json:"court"`
	Date        string `json:"date"`
	Citation    string `json:"citation"`
	Excerpt     string `json:"excerpt"`
	BindingHint string `json:"binding_hint"`
}

// EnrichedSearch is the API shape for POST /v1/search (match_summaries as map).
type EnrichedSearch struct {
	RiskSummary    string            `json:"risk_summary"`
	Checklist      []string          `json:"checklist"`
	Disclaimers    []string          `json:"disclaimers"`
	MatchSummaries map[string]string `json:"match_summaries"` // opinion_id string -> short summary
}

// enrichedSearchWire matches the strict JSON schema from the model (array form for match_summaries).
type enrichedSearchWire struct {
	RiskSummary    string              `json:"risk_summary"`
	Checklist      []string            `json:"checklist"`
	Disclaimers    []string            `json:"disclaimers"`
	MatchSummaries []enrichedMatchWire `json:"match_summaries"`
}

type enrichedMatchWire struct {
	OpinionID string `json:"opinion_id"`
	Summary   string `json:"summary"`
}

func wireToEnriched(w enrichedSearchWire) EnrichedSearch {
	out := EnrichedSearch{
		RiskSummary:    w.RiskSummary,
		Checklist:      w.Checklist,
		Disclaimers:    w.Disclaimers,
		MatchSummaries: make(map[string]string, len(w.MatchSummaries)),
	}
	for _, row := range w.MatchSummaries {
		key := strings.TrimSpace(row.OpinionID)
		if key == "" {
			continue
		}
		out.MatchSummaries[key] = strings.TrimSpace(row.Summary)
	}
	return out
}

// EnrichResults asks the model for risk panel, checklist, and per-case blurbs. bindingHint per row is informational only.
func (c *Client) EnrichResults(ctx context.Context, narrative string, role matter.Role, candidates []Candidate) (*EnrichedSearch, error) {
	if c.api == nil {
		out := &EnrichedSearch{
			RiskSummary:    "Relevance and risk depend on your specific facts and applicable law in your jurisdiction. This tool is informational only.",
			Checklist:      []string{"Gather notices and communications in chronological order.", "Verify dates and amounts.", "Consider consulting a licensed attorney in your jurisdiction for your situation."},
			Disclaimers:    []string{"Not legal advice.", "Laws vary by jurisdiction and change over time."},
			MatchSummaries: map[string]string{},
		}
		for _, cand := range candidates {
			key := fmt.Sprintf("%d", cand.OpinionID)
			out.MatchSummaries[key] = "Automated excerpt-based placeholder summary. Configure OPENAI_API_KEY for full analysis."
		}
		return out, nil
	}
	b, err := json.Marshal(map[string]any{
		"narrative":  narrative,
		"role":       string(role),
		"candidates": candidates,
	})
	if err != nil {
		return nil, err
	}
	sys := `You are a legal information assistant for landlord–tenant disputes. You do not give legal advice.
Fill the response schema using the user JSON. For match_summaries, output one array element per candidate: {"opinion_id":"<decimal string>","summary":"..."}. Cover every candidate. Do not predict case outcomes; use neutral language.`

	schema := enrichedSearchResponseSchema()
	resp, err := c.api.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: string(b)},
		},
		MaxCompletionTokens: 8192,
		ResponseFormat: &openai.ChatCompletionResponseFormat{
			Type: openai.ChatCompletionResponseFormatTypeJSONSchema,
			JSONSchema: &openai.ChatCompletionResponseFormatJSONSchema{
				Name:        "enriched_search",
				Description: "Risk panel and per-opinion summaries for retrieved cases",
				Schema:      schema,
				Strict:      true,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, errors.New("openai: empty completion")
	}
	choice := resp.Choices[0]
	raw := strings.TrimSpace(choice.Message.Content)
	if raw == "" {
		return nil, fmt.Errorf("openai: empty assistant message (finish_reason=%s)", choice.FinishReason)
	}
	payload := stripMarkdownCodeFence(raw)
	if obj := extractJSONObject(payload); obj != "" {
		payload = obj
	}
	var wire enrichedSearchWire
	if err := json.Unmarshal([]byte(payload), &wire); err != nil {
		if choice.FinishReason == openai.FinishReasonLength {
			return nil, fmt.Errorf("parse enriched json: output truncated (finish_reason=length); raise MaxCompletionTokens or shorten candidates: %w", err)
		}
		const preview = 280
		snippet := payload
		if len(snippet) > preview {
			snippet = snippet[:preview] + "…"
		}
		return nil, fmt.Errorf("parse enriched json: %w (finish_reason=%s, content_len=%d, snippet=%q)", err, choice.FinishReason, len(raw), snippet)
	}
	out := wireToEnriched(wire)
	return &out, nil
}
