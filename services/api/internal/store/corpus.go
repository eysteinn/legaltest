package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/eysteinn/legal/api/internal/jurisdiction"
	"github.com/eysteinn/legal/api/internal/matter"
	"github.com/google/uuid"
)

// ListMatchesForMatter returns persisted search hits joined to corpus rows for the UI.
func ListMatchesForMatter(ctx context.Context, db *sql.DB, matterID string) ([]matter.MatchResult, error) {
	uid, err := uuid.Parse(matterID)
	if err != nil {
		return nil, fmt.Errorf("invalid matter id: %w", err)
	}
	q := `
		SELECT mr.opinion_id, mr.rank_score,
			COALESCE(array_to_string(mr.match_reasons, '|'), ''),
			mr.binding_status, COALESCE(mr.generated_summary, ''),
			COALESCE(co.case_name, ''), COALESCE(co.court_id, ''), COALESCE(co.court_short_name, ''),
			co.opinion_date, COALESCE(co.citation, ''), COALESCE(co.precedential_status, ''),
			LEFT(COALESCE(co.plain_text, ''), 1200), COALESCE(co.us_state, ''),
			COALESCE(l.case_type, ''), COALESCE(l.classification_basis, '')
		FROM match_results mr
		JOIN corpus_opinions co ON co.id = mr.opinion_id
		LEFT JOIN corpus_opinion_labels l ON l.opinion_id = co.id
		WHERE mr.matter_id = $1
		ORDER BY mr.rank_score DESC`
	rows, err := db.QueryContext(ctx, q, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []matter.MatchResult
	for rows.Next() {
		var oid int64
		var rank float64
		var reasonsJoined, binding, summary, caseName, courtID, courtShort string
		var opDate sql.NullTime
		var citation, prec, excerpt, st, caseType, classBasis string
		if err := rows.Scan(&oid, &rank, &reasonsJoined, &binding, &summary, &caseName, &courtID, &courtShort, &opDate, &citation, &prec, &excerpt, &st, &caseType, &classBasis); err != nil {
			return nil, err
		}
		reasons := []string{}
		if reasonsJoined != "" {
			reasons = strings.Split(reasonsJoined, "|")
		}
		dateStr := ""
		if opDate.Valid {
			dateStr = opDate.Time.UTC().Format("2006-01-02")
		}
		out = append(out, matter.MatchResult{
			MatterID:          matterID,
			CaseID:            strconv.FormatInt(oid, 10),
			SimilarityScore:   rank,
			MatchReasons:      reasons,
			BindingStatus:     binding,
			GeneratedSummary:  summary,
			CaseName:          caseName,
			Court:             courtShort,
			CourtID:           courtID,
			Date:              dateStr,
			Citation:          citation,
			PrecedentialLevel: prec,
			OpinionExcerpt:       excerpt,
			State:                st,
			CaseType:             caseType,
			ClassificationBasis:  classBasis,
		})
	}
	return out, rows.Err()
}

// GetOpinion returns one corpus row for case-detail view.
func GetOpinion(ctx context.Context, db *sql.DB, opinionID int64) (matter.MatchResult, error) {
	q := `
		SELECT co.id, COALESCE(co.case_name, ''), COALESCE(co.court_id, ''), COALESCE(co.court_short_name, ''),
			co.opinion_date, COALESCE(co.citation, ''), COALESCE(co.precedential_status, ''),
			LEFT(COALESCE(co.plain_text, ''), 15000), COALESCE(co.us_state, ''),
			COALESCE(l.case_type, ''), COALESCE(l.classification_basis, '')
		FROM corpus_opinions co
		LEFT JOIN corpus_opinion_labels l ON l.opinion_id = co.id
		WHERE co.id = $1`
	var r matter.MatchResult
	var id int64
	var opDate sql.NullTime
	var citation, prec, excerpt string
	var caseType, classBasis string
	err := db.QueryRowContext(ctx, q, opinionID).Scan(
		&id, &r.CaseName, &r.CourtID, &r.Court, &opDate, &citation, &prec, &excerpt, &r.State, &caseType, &classBasis,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return matter.MatchResult{}, err
	}
	if err != nil {
		return matter.MatchResult{}, err
	}
	r.CaseID = strconv.FormatInt(id, 10)
	if r.State == "" {
		r.State = jurisdiction.StateFromCourtID(r.CourtID)
	}
	if opDate.Valid {
		r.Date = opDate.Time.UTC().Format("2006-01-02")
	}
	r.Citation = citation
	r.PrecedentialLevel = prec
	r.OpinionExcerpt = excerpt
	r.CaseType = caseType
	r.ClassificationBasis = classBasis
	r.BindingStatus = bindingFromPrecedential(prec, r.CourtID)
	return r, nil
}

// CorpusLabel is one row from corpus_opinion_labels.
type CorpusLabel struct {
	CaseType            string
	ClassificationBasis string
}

// OpinionLabelsByIDs returns corpus labels for the given opinion ids (missing ids omitted).
func OpinionLabelsByIDs(ctx context.Context, db *sql.DB, ids []int64) (map[int64]CorpusLabel, error) {
	out := make(map[int64]CorpusLabel)
	if len(ids) == 0 {
		return out, nil
	}
	ph := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		ph[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}
	q := fmt.Sprintf(
		`SELECT opinion_id, case_type, classification_basis FROM corpus_opinion_labels WHERE opinion_id IN (%s)`,
		strings.Join(ph, ","),
	)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var oid int64
		var lab CorpusLabel
		if err := rows.Scan(&oid, &lab.CaseType, &lab.ClassificationBasis); err != nil {
			return nil, err
		}
		out[oid] = lab
	}
	return out, rows.Err()
}

func bindingFromPrecedential(prec, courtID string) string {
	ps := strings.ToLower(prec)
	if strings.Contains(ps, "unpublished") || strings.Contains(ps, "non-precedential") {
		return "persuasive"
	}
	if strings.Contains(ps, "precedential") || strings.Contains(ps, "published") {
		return "binding"
	}
	if jurisdiction.IsStateHighCourtOrDCA(courtID) {
		return "binding"
	}
	return "persuasive"
}
