package ingest

import (
	"fmt"
	"sort"
	"strings"
)

// MVP ingest only supports these CourtListener-derived state codes.
var allowedIngestStates = map[string]struct{}{
	"TX": {},
	"FL": {},
	"CA": {},
}

// ParseIngestStates parses a comma-separated list of state codes (TX, FL, CA).
// Empty input includes all three. Names are case-insensitive.
func ParseIngestStates(s string) (filter map[string]struct{}, label string, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return map[string]struct{}{
			"TX": {}, "FL": {}, "CA": {},
		}, "TX, FL, CA (all)", nil
	}
	out := make(map[string]struct{})
	for _, p := range strings.Split(s, ",") {
		c := strings.ToUpper(strings.TrimSpace(p))
		if c == "" {
			continue
		}
		if _, ok := allowedIngestStates[c]; !ok {
			return nil, "", fmt.Errorf("ingest: invalid state %q (allowed: TX, FL, CA)", strings.TrimSpace(p))
		}
		out[c] = struct{}{}
	}
	if len(out) == 0 {
		return nil, "", fmt.Errorf("ingest: -states must list at least one of TX, FL, CA")
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return out, strings.Join(keys, ", "), nil
}
