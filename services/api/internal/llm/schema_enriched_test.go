package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEnrichedSearchSchemaMarshals(t *testing.T) {
	t.Parallel()
	s := enrichedSearchResponseSchema()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(b)
	for _, want := range []string{"risk_summary", "match_summaries", "opinion_id", "summary", "additionalProperties"} {
		if !strings.Contains(raw, want) {
			t.Logf("json: %s", raw)
			t.Fatalf("marshaled schema missing %q", want)
		}
	}
}
