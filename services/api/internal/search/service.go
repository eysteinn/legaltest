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

	"github.com/eysteinn/legal/api/internal/jurisdiction"
	"github.com/eysteinn/legal/api/internal/llm"
	"github.com/eysteinn/legal/api/internal/matter"
	"github.com/eysteinn/legal/api/internal/store"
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
	USState            string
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
	rows, err := s.ftSearch(ctx, terms, m.IssueType, m.State)
	if err != nil {
		return expandedTerms, nil, nil, err
	}
	rows = rerank(rows, m)
	if len(rows) > topK {
		rows = rows[:topK]
	}
	labelIDs := make([]int64, len(rows))
	for i := range rows {
		labelIDs[i] = rows[i].ID
	}
	labelMap, err := store.OpinionLabelsByIDs(ctx, s.DB, labelIDs)
	if err != nil {
		return expandedTerms, nil, nil, fmt.Errorf("opinion labels: %w", err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM match_results WHERE matter_id = $1`, uid); err != nil {
		return expandedTerms, nil, nil, fmt.Errorf("clear old results: %w", err)
	}
	cands := make([]llm.Candidate, 0, len(rows))
	results := make([]matter.MatchResult, 0, len(rows))
	for i, r := range rows {
		binding := bindingLabel(r)
		reasons := []string{"fts_rank", "indexed_corpus", fmt.Sprintf("court:%s", r.CourtID)}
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
		precStr := ""
		if r.PrecedentialStatus.Valid {
			precStr = r.PrecedentialStatus.String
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
		lbl := labelMap[r.ID]
		results = append(results, matter.MatchResult{
			MatterID:            matterID,
			CaseID:              strconv.FormatInt(r.ID, 10),
			SimilarityScore:     math.Max(0, 1.0-float64(i)*0.05),
			MatchReasons:        reasons,
			BindingStatus:       binding,
			GeneratedSummary:    "",
			CaseName:            r.CaseName,
			Court:               r.CourtShort,
			CourtID:             r.CourtID,
			Date:                dateStr,
			Citation:            cit,
			PrecedentialLevel:   precStr,
			OpinionExcerpt:      excerpt,
			State:               r.USState,
			CaseType:            lbl.CaseType,
			ClassificationBasis: lbl.ClassificationBasis,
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
		for i := range results {
			if results[i].GeneratedSummary == "" {
				continue
			}
			oid, perr := strconv.ParseInt(results[i].CaseID, 10, 64)
			if perr != nil {
				continue
			}
			_, _ = s.DB.ExecContext(ctx,
				`UPDATE match_results SET generated_summary = $3 WHERE matter_id = $1 AND opinion_id = $2`,
				uid, oid, results[i].GeneratedSummary)
		}
	} else {
		enrichedPanel = &llm.EnrichedSearch{
			RiskSummary: fmt.Sprintf("No matching opinions were found in the indexed %s corpus for this search. Try broader wording, different issue keywords, or confirm bulk ingest has loaded CourtListener data into the database.", m.State),
			Checklist: []string{
				"Rephrase your narrative with terms like eviction, notice, rent, deposit, mold, repairs, or retaliation.",
				"If you expected many cases, run cmd/ingest with your CourtListener bulk snapshot when ready.",
				"Consult a licensed attorney in your state before taking court action.",
			},
			Disclaimers: []string{
				"No matching opinions were found in the indexed subset for your state. This is informational only, not legal advice.",
			},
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

// broadFTSWeb is a loose OR query so long AND-style user strings still retrieve corpus rows.
const broadFTSWeb = "eviction OR tenant OR landlord OR rent OR notice OR mold OR deposit OR repair OR retaliation OR habitability OR lease OR possession OR forcible OR detainer OR security"

func orWebFromTerms(terms string) string {
	var picks []string
	for _, w := range strings.Fields(terms) {
		w = strings.Trim(strings.ToLower(w), ".,;:!?'\"()")
		if len(w) < 3 {
			continue
		}
		picks = append(picks, w)
		if len(picks) >= 12 {
			break
		}
	}
	if len(picks) == 0 {
		return "eviction"
	}
	return strings.Join(picks, " OR ")
}

func (s *Service) ftSearch(ctx context.Context, terms, issueType, matterState string) ([]row, error) {
	t := strings.TrimSpace(terms)
	if t == "" {
		t = "eviction"
	}
	it := strings.TrimSpace(issueType)
	if it == "" {
		it = "eviction"
	}

	scan := func(rows *sql.Rows) ([]row, error) {
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.ID, &r.ClusterID, &r.CourtID, &r.CourtShort, &r.CaseName, &r.OpinionDate, &r.Citation, &r.PrecedentialStatus, &r.PlainText, &r.USState, &r.FTSScore); err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, rows.Err()
	}

	qWeb := `
		SELECT co.id, co.cluster_id, co.court_id, COALESCE(co.court_short_name, ''), co.case_name, co.opinion_date, co.citation, co.precedential_status, co.plain_text, COALESCE(co.us_state, ''),
			ts_rank_cd(cs.search_vector, websearch_to_tsquery('english', $1), 32) AS fts
		FROM corpus_opinions co
		JOIN corpus_search cs ON cs.opinion_id = co.id
		WHERE cs.search_vector @@ websearch_to_tsquery('english', $1) AND co.us_state = $2
		ORDER BY fts DESC NULLS LAST
		LIMIT $3`
	qPlain := `
		SELECT co.id, co.cluster_id, co.court_id, COALESCE(co.court_short_name, ''), co.case_name, co.opinion_date, co.citation, co.precedential_status, co.plain_text, COALESCE(co.us_state, ''),
			ts_rank_cd(cs.search_vector, plainto_tsquery('english', $1), 32) AS fts
		FROM corpus_opinions co
		JOIN corpus_search cs ON cs.opinion_id = co.id
		WHERE cs.search_vector @@ plainto_tsquery('english', $1) AND co.us_state = $2
		ORDER BY fts DESC NULLS LAST
		LIMIT $3`

	try := func(q, arg string) ([]row, error) {
		rows, err := s.DB.QueryContext(ctx, q, arg, matterState, maxCandidatesFTS)
		if err != nil {
			return nil, err
		}
		return scan(rows)
	}

	var firstErr error
	anyQueryOK := false

	webTries := []string{t, orWebFromTerms(t), it, "eviction", broadFTSWeb}
	seen := map[string]struct{}{}
	for _, q := range webTries {
		if _, ok := seen[q]; ok {
			continue
		}
		seen[q] = struct{}{}
		out, err := try(qWeb, q)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		anyQueryOK = true
		if len(out) > 0 {
			return out, nil
		}
	}

	plainTries := []string{t, it, "eviction"}
	seen = map[string]struct{}{}
	for _, q := range plainTries {
		if _, ok := seen[q]; ok {
			continue
		}
		seen[q] = struct{}{}
		out, err := try(qPlain, q)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		anyQueryOK = true
		if len(out) > 0 {
			return out, nil
		}
	}

	if !anyQueryOK && firstErr != nil {
		return nil, fmt.Errorf("fts query: %w", firstErr)
	}
	return []row{}, nil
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
	if jurisdiction.IsStateHighCourtOrDCA(r.CourtID) {
		return "binding"
	}
	return "persuasive"
}
