-- +goose Up
ALTER TABLE reviews
    ADD COLUMN content_json JSONB,
    ADD COLUMN published_at TIMESTAMPTZ;

UPDATE reviews
SET published_at = created_at
WHERE published_at IS NULL;

CREATE INDEX idx_reviews_published_created
    ON reviews (COALESCE(published_at, created_at) DESC, id DESC)
    WHERE deleted_at IS NULL;

-- Unified drafts table for book reviews (kind='review') and future blog posts (kind='post')
CREATE TABLE article_drafts (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'review' CHECK (kind IN ('review', 'post')),
    book_id BIGINT,
    review_id BIGINT REFERENCES reviews(id) ON DELETE SET NULL,
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    content_html TEXT NOT NULL DEFAULT '',
    content_json JSONB,
    vote_star INTEGER NOT NULL DEFAULT 0 CHECK (vote_star BETWEEN 0 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX uq_article_drafts_user_book_review
    ON article_drafts (user_id, book_id)
    WHERE kind = 'review' AND book_id IS NOT NULL;

CREATE UNIQUE INDEX uq_article_drafts_review_id
    ON article_drafts (review_id)
    WHERE review_id IS NOT NULL;

CREATE INDEX idx_article_drafts_user_updated
    ON article_drafts (user_id, updated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS article_drafts;
DROP INDEX IF EXISTS idx_reviews_published_created;

ALTER TABLE reviews
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS content_json;
