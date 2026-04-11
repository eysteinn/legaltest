package llm

import (
	"encoding/json"
	"testing"
)

func TestStripMarkdownCodeFence(t *testing.T) {
	t.Parallel()
	in := "```json\n{\"a\":1}\n```"
	got := stripMarkdownCodeFence(in)
	if got != `{"a":1}` {
		t.Fatalf("got %q", got)
	}
}

func TestExtractJSONObject(t *testing.T) {
	t.Parallel()
	s := "Here is the result:\n{\"risk_summary\":\"x\",\"checklist\":[\"a\"],\"disclaimers\":[],\"match_summaries\":{}}"
	got := extractJSONObject(s)
	if got == "" || !jsonValid(got) {
		t.Fatalf("got %q", got)
	}
}

func jsonValid(s string) bool {
	var v any
	return json.Unmarshal([]byte(s), &v) == nil
}
