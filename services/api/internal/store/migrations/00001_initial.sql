-- +goose Up
CREATE TABLE matters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    state TEXT NOT NULL CHECK (state = 'TX'),
    property_type TEXT,
    issue_type TEXT NOT NULL,
    narrative TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('landlord', 'tenant')),
    extracted_facts_json TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE corpus_opinions (
    id BIGINT PRIMARY KEY,
    cluster_id BIGINT NOT NULL,
    court_id TEXT NOT NULL,
    court_short_name TEXT,
    case_name TEXT NOT NULL DEFAULT '',
    opinion_date DATE,
    citation TEXT,
    precedential_status TEXT,
    plain_text TEXT NOT NULL DEFAULT ''
);

CREATE INDEX corpus_opinions_court_id_idx ON corpus_opinions (court_id);

ALTER TABLE corpus_opinions ADD COLUMN search_vector tsvector
    GENERATED ALWAYS AS (to_tsvector('english', coalesce(plain_text, ''))) STORED;

CREATE INDEX corpus_opinions_search_idx ON corpus_opinions USING GIN (search_vector);

CREATE TABLE match_results (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    matter_id UUID NOT NULL REFERENCES matters(id) ON DELETE CASCADE,
    opinion_id BIGINT NOT NULL REFERENCES corpus_opinions(id) ON DELETE CASCADE,
    rank_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    match_reasons TEXT[] NOT NULL DEFAULT '{}',
    binding_status TEXT NOT NULL DEFAULT '',
    generated_summary TEXT,
    risk_summary TEXT,
    checklist_json JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (matter_id, opinion_id)
);

CREATE INDEX match_results_matter_idx ON match_results (matter_id);

-- +goose Down
DROP TABLE IF EXISTS match_results;
DROP TABLE IF EXISTS corpus_opinions;
DROP TABLE IF EXISTS matters;
