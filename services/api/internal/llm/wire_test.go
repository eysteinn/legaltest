package llm

import "testing"

func TestWireToEnriched(t *testing.T) {
	t.Parallel()
	got := wireToEnriched(enrichedSearchWire{
		RiskSummary: "r",
		Checklist:   []string{"a"},
		Disclaimers: []string{"d"},
		MatchSummaries: []enrichedMatchWire{
			{OpinionID: "42", Summary: "s1"},
			{OpinionID: " 99 ", Summary: " s2 "},
		},
	})
	if got.MatchSummaries["42"] != "s1" || got.MatchSummaries["99"] != "s2" {
		t.Fatalf("%#v", got.MatchSummaries)
	}
}
