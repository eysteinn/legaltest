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
// match_summaries is an array of {opinion_id, summary} so strict mode can use additionalProperties:false
// everywhere (OpenAI rejects dynamic-key maps with strict+json_schema).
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
				Type:        jsonschema.Array,
				Description: "One object per candidate opinion: opinion_id as decimal string, summary 2–3 neutral sentences.",
				Items: &jsonschema.Definition{
					Type: jsonschema.Object,
					Properties: map[string]jsonschema.Definition{
						"opinion_id": {
							Type:        jsonschema.String,
							Description: "Candidate opinion id as a decimal string, matching the input.",
						},
						"summary": {
							Type:        jsonschema.String,
							Description: "Neutral summary of possible relevance; not legal advice.",
						},
					},
					Required:             []string{"opinion_id", "summary"},
					AdditionalProperties: false,
				},
			},
		},
		Required:             []string{"risk_summary", "checklist", "disclaimers", "match_summaries"},
		AdditionalProperties: false,
	}
}
