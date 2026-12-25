-- +goose Up
ALTER TABLE books
    ADD COLUMN source_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN image_urls TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN publisher TEXT NOT NULL DEFAULT '',
    ADD COLUMN company TEXT NOT NULL DEFAULT '',
    ADD COLUMN translator TEXT NOT NULL DEFAULT '',
    ADD COLUMN page_count INTEGER,
    ADD COLUMN size TEXT NOT NULL DEFAULT '',
    ADD COLUMN cover_type TEXT NOT NULL DEFAULT '',
    ADD COLUMN published_at TIMESTAMPTZ;

CREATE UNIQUE INDEX idx_books_source_key ON books (source_key) WHERE source_key <> '';

ALTER TABLE user_books
    ADD COLUMN user_uploaded_image_urls TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE user_books
    DROP COLUMN IF EXISTS user_uploaded_image_urls;

DROP INDEX IF EXISTS idx_books_source_key;

ALTER TABLE books
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS cover_type,
    DROP COLUMN IF EXISTS size,
    DROP COLUMN IF EXISTS page_count,
    DROP COLUMN IF EXISTS translator,
    DROP COLUMN IF EXISTS company,
    DROP COLUMN IF EXISTS publisher,
    DROP COLUMN IF EXISTS image_urls,
    DROP COLUMN IF EXISTS source_key;
