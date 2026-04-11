package jurisdiction

import "strings"

// CA federal district & bankruptcy courts (CourtListener ids — not covered by prefix "cal").
var californiaFederalIDs = map[string]struct{}{
	"cand": {}, "caed": {}, "cacd": {}, "casd": {},
	"caeb": {}, "casb": {}, "canb": {}, "cacb": {},
}

// TX federal district courts.
var texasFederalIDs = map[string]struct{}{
	"txnd": {}, "txsd": {}, "txed": {}, "txwd": {}, "txnb": {}, "txsb": {},
}

// StateFromCourtID maps a CourtListener court id to US state (TX, FL, CA) or "".
func StateFromCourtID(courtID string) string {
	s := strings.ToLower(strings.TrimSpace(courtID))
	if s == "" {
		return ""
	}
	if isTexasCourtID(s) {
		return "TX"
	}
	if isFloridaCourtID(s) {
		return "FL"
	}
	if isCaliforniaCourtID(s) {
		return "CA"
	}
	return ""
}

// IsThreeStateCourt reports whether court_id is in the indexed TX / FL / CA set.
func IsThreeStateCourt(courtID string) bool {
	return StateFromCourtID(courtID) != ""
}

// IsTexasCourt is kept for tests and callers that only care about Texas membership.
func IsTexasCourt(courtID string) bool {
	s := strings.ToLower(strings.TrimSpace(courtID))
	return s != "" && isTexasCourtID(s)
}

func isTexasCourtID(s string) bool {
	if strings.HasPrefix(s, "tex") {
		return true
	}
	_, ok := texasFederalIDs[s]
	return ok
}

func isFloridaCourtID(s string) bool {
	return strings.HasPrefix(s, "fl")
}

func isCaliforniaCourtID(s string) bool {
	if strings.HasPrefix(s, "cal") {
		return true
	}
	_, ok := californiaFederalIDs[s]
	return ok
}

// IsStateHighCourtOrDCA returns true for likely binding state-level opinions (heuristic for UI).
func IsStateHighCourtOrDCA(courtID string) bool {
	s := strings.ToLower(strings.TrimSpace(courtID))
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, "tex") || strings.HasPrefix(s, "fla") || strings.HasPrefix(s, "cal") {
		return true
	}
	return false
}
