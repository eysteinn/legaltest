package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/eysteinn/legal/api/internal/matter"
	openai "github.com/sashabaranov/go-openai"
)

var wordCleaner = regexp.MustCompile(`[^a-zA-Z0-9]+`)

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
		return FallbackTerms(narrative, issueType), nil
	}
	prompt := fmt.Sprintf(`You help search a Texas landlord-tenant case law database. The user issue type is: %s.
Output a single line of English search keywords and short phrases (space-separated, no quotes, no JSON) that would match relevant court opinions about eviction, retaliation, habitability, repairs, rent, notices, and similar. Do not invent facts. Maximum 40 words.

User description:
%s`, issueType, narrative)

	resp, err := c.api.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{Role: "system", Content: "You output only a single line of search terms."},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.3,
		MaxTokens:   120,
	})
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("openai: empty completion")
	}
	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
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

// EnrichedSearch is parsed JSON from the model for POST /v1/search response.
type EnrichedSearch struct {
	RiskSummary    string            `json:"risk_summary"`
	Checklist      []string          `json:"checklist"`
	Disclaimers    []string          `json:"disclaimers"`
	MatchSummaries map[string]string `json:"match_summaries"` // opinion_id string -> short summary
}

// EnrichResults asks the model for risk panel, checklist, and per-case blurbs. bindingHint per row is informational only.
func (c *Client) EnrichResults(ctx context.Context, narrative string, role matter.Role, candidates []Candidate) (*EnrichedSearch, error) {
	if c.api == nil {
		out := &EnrichedSearch{
			RiskSummary:    "Relevance and risk depend on your specific facts and current Texas law. This tool is informational only.",
			Checklist:      []string{"Gather notices and communications in chronological order.", "Verify dates and amounts.", "Consider consulting a licensed Texas attorney for your situation."},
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
	sys := `You are a legal information assistant for Texas landlord-tenant disputes. You do NOT give legal advice.
Respond with a single JSON object only, using this shape:
{"risk_summary": string (2-4 sentences, informational),
 "checklist": [string] (5-10 practical non-advice checklist items),
 "disclaimers": [string] (include that this is not legal advice and laws vary),
 "match_summaries": { "<opinion_id as string>": "2-3 sentence neutral summary of why the case might be relevant" }}
Do not predict case outcomes. Use neutral language. Opinion ids must match the input candidate opinion_id values as decimal strings.`

	resp, err := c.api.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: string(b)},
		},
		Temperature: 0.4,
		MaxTokens:   2000,
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, errors.New("openai: empty completion")
	}
	var out EnrichedSearch
	if err := json.Unmarshal([]byte(resp.Choices[0].Message.Content), &out); err != nil {
		return nil, fmt.Errorf("parse enriched json: %w", err)
	}
	if out.MatchSummaries == nil {
		out.MatchSummaries = map[string]string{}
	}
	return &out, nil
}
