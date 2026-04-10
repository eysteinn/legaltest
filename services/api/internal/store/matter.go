package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eysteinn/legal/api/internal/matter"
	"github.com/google/uuid"
)

// MatterStore persists query matters.
type MatterStore struct {
	DB *sql.DB
}

// InsertMatter inserts a matter and returns it with ID and CreatedAt populated.
func (s *MatterStore) InsertMatter(ctx context.Context, m matter.QueryMatter) (matter.QueryMatter, error) {
	id := uuid.New()
	q := `INSERT INTO matters (id, state, property_type, issue_type, narrative, role, extracted_facts_json, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, state, COALESCE(property_type, ''), issue_type, narrative, role, COALESCE(extracted_facts_json, ''), created_at`
	var out matter.QueryMatter
	var roleStr string
	err := s.DB.QueryRowContext(ctx, q,
		id, m.State, nullStr(m.PropertyType), m.IssueType, m.Narrative, string(m.Role), nullStr(m.ExtractedFactsJSON), time.Now().UTC(),
	).Scan(&out.MatterID, &out.State, &out.PropertyType, &out.IssueType, &out.Narrative, &roleStr, &out.ExtractedFactsJSON, &out.CreatedAt)
	if err != nil {
		return matter.QueryMatter{}, err
	}
	out.Role = matter.Role(roleStr)
	return out, nil
}

func nullStr(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

// GetMatter loads a matter by UUID string.
func (s *MatterStore) GetMatter(ctx context.Context, matterID string) (matter.QueryMatter, error) {
	uid, err := uuid.Parse(matterID)
	if err != nil {
		return matter.QueryMatter{}, err
	}
	q := `SELECT id::text, state, COALESCE(property_type, ''), issue_type, narrative, role, COALESCE(extracted_facts_json, ''), created_at
		FROM matters WHERE id = $1`
	var out matter.QueryMatter
	var roleStr string
	err = s.DB.QueryRowContext(ctx, q, uid).Scan(
		&out.MatterID, &out.State, &out.PropertyType, &out.IssueType, &out.Narrative, &roleStr, &out.ExtractedFactsJSON, &out.CreatedAt,
	)
	if err == nil {
		out.Role = matter.Role(roleStr)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return matter.QueryMatter{}, err
	}
	return out, err
}
