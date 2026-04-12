package matter

import "time"

// Role is landlord/property manager vs tenant (see product design).
type Role string

const (
	RoleLandlord Role = "landlord"
	RoleTenant   Role = "tenant"
)

// QueryMatter is a user-submitted narrative and metadata (minimal data model).
type QueryMatter struct {
	MatterID           string    `json:"matter_id"`
	UserID             string    `json:"user_id,omitempty"`
	State              string    `json:"state"`
	PropertyType       string    `json:"property_type,omitempty"`
	IssueType          string    `json:"issue_type"`
	Narrative          string    `json:"narrative"`
	Role               Role      `json:"role"`
	ExtractedFactsJSON string    `json:"extracted_facts_json,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

// Case is a court opinion record in the corpus (minimal data model).
type Case struct {
	CaseID            string   `json:"case_id"`
	CaseName          string   `json:"case_name"`
	Court             string   `json:"court"`
	State             string   `json:"state"`
	Date              string   `json:"date"`
	Citation          string   `json:"citation"`
	OpinionText       string   `json:"opinion_text,omitempty"`
	PrecedentialLevel string   `json:"precedential_level,omitempty"`
	IssueTags         []string `json:"issue_tags,omitempty"`
	Summary           string   `json:"summary,omitempty"`
}

// MatchResult links a matter to a retrieved case with generated content.
type MatchResult struct {
	MatterID          string   `json:"matter_id"`
	CaseID            string   `json:"case_id"`
	SimilarityScore   float64  `json:"similarity_score"`
	MatchReasons      []string `json:"match_reasons,omitempty"`
	BindingStatus     string   `json:"binding_status"`
	GeneratedSummary  string   `json:"generated_summary,omitempty"`
	CaseName          string   `json:"case_name,omitempty"`
	Court             string   `json:"court,omitempty"`
	CourtID           string   `json:"court_id,omitempty"`
	Date              string   `json:"date,omitempty"`
	Citation          string   `json:"citation,omitempty"`
	PrecedentialLevel string   `json:"precedential_level,omitempty"`
	OpinionExcerpt    string   `json:"opinion_excerpt,omitempty"`
	State             string   `json:"state,omitempty"`
	// CaseType is the corpus rule-based topic tag (corpus_opinion_labels.case_type), not a court holding.
	CaseType string `json:"case_type,omitempty"`
	// ClassificationBasis records which signal won (e.g. fts_landlord_tenant); for transparency / tooling.
	ClassificationBasis string `json:"classification_basis,omitempty"`
}
