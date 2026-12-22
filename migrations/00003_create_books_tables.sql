-- +goose Up
CREATE TABLE books (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    product_key TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    isbn13 BIGINT,
    description TEXT NOT NULL DEFAULT '',
    cover_image_url TEXT NOT NULL DEFAULT '',
    rating_average DOUBLE PRECISION NOT NULL DEFAULT 0,
    rating_count INTEGER NOT NULL DEFAULT 0,
    owners_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_books_created_at ON books (created_at DESC);
CREATE INDEX idx_books_rating_count ON books (rating_count DESC);
CREATE INDEX idx_books_trending ON books (rating_count, rating_average);

CREATE TABLE book_attachments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    file_url TEXT NOT NULL,
    nth INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_book_attachments_book_nth ON book_attachments (book_id, nth);

CREATE TABLE user_books (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    custom_name TEXT,
    custom_author TEXT,
    custom_description TEXT,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_user_books_user_active ON user_books (user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_user_books_active_unique ON user_books (user_id, book_id) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS user_books;
DROP TABLE IF EXISTS book_attachments;
DROP TABLE IF EXISTS books;
