-- +goose Up
CREATE TABLE collections (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id BIGINT NOT NULL,
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    banner_url TEXT NOT NULL DEFAULT '',
    collection_type TEXT NOT NULL DEFAULT 'collection' CHECK (collection_type IN ('collection', 'shelf', 'vote', 'obook_data')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    books_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_collections_owner_created ON collections (owner_id, created_at DESC);
CREATE INDEX idx_collections_public_list ON collections (created_at DESC) WHERE is_default = false AND books_count > 0;

CREATE TABLE collection_books (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id BIGINT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    book_id BIGINT NOT NULL,
    votes_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_collection_books_col_book UNIQUE (collection_id, book_id)
);

CREATE INDEX idx_collection_books_col_votes ON collection_books (collection_id, votes_count DESC, id DESC);
CREATE INDEX idx_collection_books_book_id ON collection_books (book_id);

-- +goose Down
DROP TABLE IF EXISTS collection_books;
DROP TABLE IF EXISTS collections;
