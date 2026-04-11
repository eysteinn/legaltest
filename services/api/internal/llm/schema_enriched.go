package llm

import "github.com/sashabaranov/go-openai/jsonschema"

// expandSearchTermsSchema constrains query expansion to one line of keywords for FTS.
func expandSearchTermsSchema() *jsonschema.Definition {
	return &jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"search_terms": {
				Type:        jsonschema.String,
				Description: "Single line of space-separated English keywords and short phrases for full-text search (no JSON, no quotes).",
			},
		},
		Required:             []string{"search_terms"},
		AdditionalProperties: false,
	}
}

// enrichedSearchResponseSchema is the OpenAI Structured Outputs schema for EnrichResults.
// match_summaries uses additionalProperties (dynamic opinion_id keys → string summaries).
func enrichedSearchResponseSchema() *jsonschema.Definition {
	return &jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"risk_summary": {
				Type:        jsonschema.String,
				Description: "2–4 sentences, informational only; not legal advice; no outcome predictions.",
			},
			"checklist": {
				Type:        jsonschema.Array,
				Description: "5–10 practical, non-advice checklist items.",
				Items:       &jsonschema.Definition{Type: jsonschema.String},
			},
			"disclaimers": {
				Type:        jsonschema.Array,
				Description: "Include that this is not legal advice and laws vary.",
				Items:       &jsonschema.Definition{Type: jsonschema.String},
			},
			"match_summaries": {
				Type:        jsonschema.Object,
				Description: "Keys are candidate opinion_id values as decimal strings; values are 2–3 sentence neutral summaries of possible relevance.",
				AdditionalProperties: jsonschema.Definition{
					Type: jsonschema.String,
				},
			},
		},
		Required:             []string{"risk_summary", "checklist", "disclaimers", "match_summaries"},
		AdditionalProperties: false,
	}
}
