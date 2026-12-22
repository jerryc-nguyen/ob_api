-- +goose Up
CREATE TABLE search_documents (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('book', 'collection')),
    entity_id BIGINT NOT NULL,
    slug TEXT NOT NULL,
    title TEXT NOT NULL,
    subtitle TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    search_text TEXT NOT NULL DEFAULT '',
    tsv TSVECTOR,
    popularity_score INTEGER NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_search_documents_entity UNIQUE (entity_type, entity_id)
);

CREATE INDEX idx_search_documents_tsv ON search_documents USING GIN (tsv);
CREATE INDEX idx_search_documents_trgm ON search_documents USING GIN (search_text gin_trgm_ops);
CREATE INDEX idx_search_documents_type_pop ON search_documents (entity_type, popularity_score DESC, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS search_documents;
