package ingest

import "strings"

// IsTexasCourt returns true for CourtListener court ids that belong to Texas state or Texas federal district courts.
func IsTexasCourt(courtID string) bool {
	s := strings.ToLower(strings.TrimSpace(courtID))
	if s == "" {
		return false
	}
	// Texas state courts (supreme, appellate, trial) use ids like tex, texapp, texcrimapp, etc.
	if strings.HasPrefix(s, "tex") {
		return true
	}
	// Texas federal district courts
	for _, d := range []string{"txnd", "txsd", "txed", "txwd", "txnb", "txsb"} {
		if s == d {
			return true
		}
	}
	return false
}
