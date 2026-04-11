-- Matters: allow Florida and California in addition to Texas.
ALTER TABLE matters DROP CONSTRAINT IF EXISTS matters_state_check;
ALTER TABLE matters ADD CONSTRAINT matters_state_check CHECK (state IN ('TX', 'FL', 'CA'));

-- Corpus: persisted US state for search filtering (matches ingest / CourtListener ids).
ALTER TABLE corpus_opinions ADD COLUMN IF NOT EXISTS us_state TEXT CHECK (us_state IS NULL OR us_state IN ('TX', 'FL', 'CA'));

CREATE INDEX IF NOT EXISTS corpus_opinions_us_state_idx ON corpus_opinions (us_state);

-- Backfill from court_id using same rules as services/api/internal/jurisdiction/court.go
UPDATE corpus_opinions SET us_state = CASE
  WHEN lower(court_id) LIKE 'tex%' OR court_id IN ('txnd','txsd','txed','txwd','txnb','txsb') THEN 'TX'
  WHEN lower(court_id) LIKE 'fl%' THEN 'FL'
  WHEN lower(court_id) LIKE 'cal%' OR court_id IN ('cand','caed','cacd','casd','caeb','casb','canb','cacb') THEN 'CA'
  ELSE us_state
END
WHERE us_state IS NULL;
