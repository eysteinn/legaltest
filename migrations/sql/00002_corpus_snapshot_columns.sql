-- Track which CourtListener bulk snapshot produced each row; supports merge ingests.
ALTER TABLE corpus_opinions ADD COLUMN IF NOT EXISTS source_snapshot TEXT;
ALTER TABLE corpus_opinions ADD COLUMN IF NOT EXISTS ingested_at TIMESTAMPTZ NOT NULL DEFAULT now();
