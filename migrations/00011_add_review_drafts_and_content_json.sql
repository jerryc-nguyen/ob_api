-- +goose Up
ALTER TABLE reviews
    ADD COLUMN content_json JSONB,
    ADD COLUMN status TEXT NOT NULL DEFAULT 'published'
        CHECK (status IN ('draft', 'published')),
    ADD COLUMN published_at TIMESTAMPTZ;

-- Backfill published_at for existing published reviews
UPDATE reviews
SET published_at = created_at
WHERE status = 'published' AND published_at IS NULL;

-- Enforce at most one active draft review per user per book (legacy published reviews may have historical duplicates)
CREATE UNIQUE INDEX uq_reviews_user_book_draft_active
    ON reviews (user_id, book_id)
    WHERE status = 'draft' AND confirmed_origin = true AND deleted_at IS NULL;

-- Optimize public feeds and book review listings
CREATE INDEX idx_reviews_published_created
    ON reviews (published_at DESC, id DESC)
    WHERE status = 'published' AND deleted_at IS NULL;

CREATE INDEX idx_reviews_book_published
    ON reviews (book_id, published_at DESC, id DESC)
    WHERE status = 'published' AND deleted_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_reviews_book_published;
DROP INDEX IF EXISTS idx_reviews_published_created;
DROP INDEX IF EXISTS uq_reviews_user_book_draft_active;

ALTER TABLE reviews
    DROP COLUMN IF EXISTS published_at,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS content_json;
