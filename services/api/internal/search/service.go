package search

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eysteinn/legal/api/internal/llm"
	"github.com/eysteinn/legal/api/internal/matter"
	"github.com/google/uuid"
)

// Service runs FTS retrieval, reranking, persistence, and LLM enrichment.
type Service struct {
	DB  *sql.DB
	LLM *llm.Client
}

const (
	maxCandidatesFTS = 100
	topK             = 7
	excerptLen       = 600
)

// row is a FTS hit before rerank.
type row struct {
	ID                 int64
	ClusterID          int64
	CourtID            string
	CourtShort         string
	CaseName           string
	OpinionDate        sql.NullTime
	Citation           sql.NullString
	PrecedentialStatus sql.NullString
	PlainText          string
	FTSScore           float64
}

// RunSearch loads the matter, expands query terms, FTS, reranks, persists, enriches with LLM.
func (s *Service) RunSearch(ctx context.Context, matterID string) (expandedTerms string, matches []matter.MatchResult, panel *llm.EnrichedSearch, err error) {
	uid, err := uuid.Parse(matterID)
	if err != nil {
		return "", nil, nil, fmt.Errorf("invalid matter id: %w", err)
	}
	m, err := s.loadMatter(ctx, uid)
	if err != nil {
		return "", nil, nil, err
	}
	terms, err := s.LLM.ExpandSearchTerms(ctx, m.Narrative, m.IssueType)
	if err != nil {
		return "", nil, nil, fmt.Errorf("query expansion: %w", err)
	}
	if len(terms) > 800 {
		terms = terms[:800]
	}
	expandedTerms = terms
	rows, err := s.ftSearch(ctx, terms)
	if err != nil {
		return expandedTerms, nil, nil, err
	}
	rows = rerank(rows, m)
	if len(rows) > topK {
		rows = rows[:topK]
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM match_results WHERE matter_id = $1`, uid); err != nil {
		return expandedTerms, nil, nil, fmt.Errorf("clear old results: %w", err)
	}
	cands := make([]llm.Candidate, 0, len(rows))
	results := make([]matter.MatchResult, 0, len(rows))
	for i, r := range rows {
		binding := bindingLabel(r)
		reasons := []string{"fts_rank", "texas_corpus", fmt.Sprintf("court:%s", r.CourtID)}
		q := `INSERT INTO match_results (matter_id, opinion_id, rank_score, match_reasons, binding_status)
			VALUES ($1, $2, $3, $4, $5)`
		_, err := s.DB.ExecContext(ctx, q, uid, r.ID, 1.0-float64(i)*0.01, reasons, binding)
		if err != nil {
			return expandedTerms, nil, nil, fmt.Errorf("insert match: %w", err)
		}
		dateStr := ""
		if r.OpinionDate.Valid {
			dateStr = r.OpinionDate.Time.UTC().Format("2006-01-02")
		}
		cit := ""
		if r.Citation.Valid {
			cit = r.Citation.String
		}
		excerpt := r.PlainText
		if len(excerpt) > excerptLen {
			excerpt = excerpt[:excerptLen] + "…"
		}
		cands = append(cands, llm.Candidate{
			OpinionID:   r.ID,
			CaseName:    r.CaseName,
			Court:       r.CourtShort,
			Date:        dateStr,
			Citation:    cit,
			Excerpt:     excerpt,
			BindingHint: binding,
		})
		results = append(results, matter.MatchResult{
			MatterID:         matterID,
			CaseID:           strconv.FormatInt(r.ID, 10),
			SimilarityScore:  math.Max(0, 1.0-float64(i)*0.05),
			MatchReasons:     reasons,
			BindingStatus:    binding,
			GeneratedSummary: "",
		})
	}
	var enrichedPanel *llm.EnrichedSearch
	if len(cands) > 0 {
		enrichedPanel, err = s.LLM.EnrichResults(ctx, m.Narrative, m.Role, cands)
		if err != nil {
			return expandedTerms, nil, nil, fmt.Errorf("enrich: %w", err)
		}
		for i := range results {
			key := results[i].CaseID
			if enrichedPanel.MatchSummaries != nil {
				if sum, ok := enrichedPanel.MatchSummaries[key]; ok {
					results[i].GeneratedSummary = sum
				}
			}
		}
	} else {
		enrichedPanel = &llm.EnrichedSearch{
			Disclaimers: []string{"No matching opinions were found in the Texas subset. This is informational only, not legal advice."},
		}
	}
	return expandedTerms, results, enrichedPanel, nil
}

func (s *Service) loadMatter(ctx context.Context, id uuid.UUID) (matter.QueryMatter, error) {
	q := `SELECT id::text, state, COALESCE(property_type, ''), issue_type, narrative, role, COALESCE(extracted_facts_json, ''), created_at FROM matters WHERE id = $1`
	var m matter.QueryMatter
	var roleStr string
	err := s.DB.QueryRowContext(ctx, q, id).Scan(
		&m.MatterID, &m.State, &m.PropertyType, &m.IssueType, &m.Narrative, &roleStr, &m.ExtractedFactsJSON, &m.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return matter.QueryMatter{}, fmt.Errorf("matter not found")
	}
	if err != nil {
		return matter.QueryMatter{}, err
	}
	m.Role = matter.Role(roleStr)
	return m, nil
}

func (s *Service) ftSearch(ctx context.Context, terms string) ([]row, error) {
	if strings.TrimSpace(terms) == "" {
		terms = "eviction"
	}
	scan := func(rows *sql.Rows) ([]row, error) {
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.ID, &r.ClusterID, &r.CourtID, &r.CourtShort, &r.CaseName, &r.OpinionDate, &r.Citation, &r.PrecedentialStatus, &r.PlainText, &r.FTSScore); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}
	qWeb := `
		SELECT id, cluster_id, court_id, COALESCE(court_short_name, ''), case_name, opinion_date, citation, precedential_status, plain_text,
			ts_rank_cd(search_vector, websearch_to_tsquery('english', $1), 32) AS fts
		FROM corpus_opinions
		WHERE search_vector @@ websearch_to_tsquery('english', $1)
		ORDER BY fts DESC
		LIMIT $2`
	rows, err := s.DB.QueryContext(ctx, qWeb, terms, maxCandidatesFTS)
	if err != nil {
		qPlain := `
			SELECT id, cluster_id, court_id, COALESCE(court_short_name, ''), case_name, opinion_date, citation, precedential_status, plain_text,
				ts_rank_cd(search_vector, plainto_tsquery('english', $1), 32) AS fts
			FROM corpus_opinions
			WHERE search_vector @@ plainto_tsquery('english', $1)
			ORDER BY fts DESC
			LIMIT $2`
		rows, err = s.DB.QueryContext(ctx, qPlain, terms, maxCandidatesFTS)
		if err != nil {
			return nil, fmt.Errorf("fts query: %w", err)
		}
	}
	return scan(rows)
}

func rerank(in []row, m matter.QueryMatter) []row {
	if len(in) == 0 {
		return in
	}
	type scored struct {
		r row
		s float64
	}
	var xs []scored
	for _, r := range in {
		s := r.FTSScore
		// Recency: prefer newer opinions when dates exist
		if r.OpinionDate.Valid {
			years := time.Since(r.OpinionDate.Time).Hours() / 24 / 365.25
			if years < 0 {
				years = 0
			}
			s += 0.05 * math.Exp(-years/15) // small boost for newer
		}
		// Issue keyword overlap with narrative (very light)
		n := strings.ToLower(m.Narrative + " " + m.IssueType)
		for _, kw := range []string{"evict", "retaliat", "mold", "repair", "habit", "rent", "notice", "deposit"} {
			if strings.Contains(n, kw) && strings.Contains(strings.ToLower(r.PlainText[:min(2000, len(r.PlainText))]), kw) {
				s += 0.02
			}
		}
		xs = append(xs, scored{r: r, s: s})
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].s > xs[j].s })
	out := make([]row, len(xs))
	for i := range xs {
		out[i] = xs[i].r
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func bindingLabel(r row) string {
	ps := ""
	if r.PrecedentialStatus.Valid {
		ps = strings.ToLower(r.PrecedentialStatus.String)
	}
	if strings.Contains(ps, "unpublished") || strings.Contains(ps, "non-precedential") {
		return "persuasive"
	}
	if strings.Contains(ps, "precedential") || strings.Contains(ps, "published") {
		return "binding"
	}
	// Texas state appellate vs federal
	if strings.HasPrefix(strings.ToLower(r.CourtID), "tex") {
		return "binding"
	}
	return "persuasive"
}
