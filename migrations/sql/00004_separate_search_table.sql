-- Move search_vector out of corpus_opinions into a dedicated table.
-- This decouples search indexing from data ingestion and future-proofs
-- for pgvector embeddings.

CREATE TABLE IF NOT EXISTS corpus_search (
    opinion_id BIGINT PRIMARY KEY REFERENCES corpus_opinions(id) ON DELETE CASCADE,
    search_vector tsvector NOT NULL
);

CREATE INDEX IF NOT EXISTS corpus_search_idx ON corpus_search USING GIN (search_vector);

-- Migrate existing data (if search_vector column exists on corpus_opinions).
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'corpus_opinions' AND column_name = 'search_vector'
    ) THEN
        INSERT INTO corpus_search (opinion_id, search_vector)
        SELECT id, search_vector FROM corpus_opinions
        WHERE search_vector IS NOT NULL
        ON CONFLICT (opinion_id) DO NOTHING;

        DROP INDEX IF EXISTS corpus_opinions_search_idx;
        ALTER TABLE corpus_opinions DROP COLUMN IF EXISTS search_vector;
    END IF;
END $$;
