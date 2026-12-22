-- +goose Up
CREATE TABLE reviews (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    book_id BIGINT NOT NULL,
    product_key TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    content_html TEXT NOT NULL DEFAULT '',
    vote_star INTEGER NOT NULL DEFAULT 0 CHECK (vote_star BETWEEN 0 AND 5),
    confirmed_origin BOOLEAN NOT NULL DEFAULT true,
    cached_votes_up INTEGER NOT NULL DEFAULT 0,
    comments_count INTEGER NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reviews_active_created ON reviews (created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_reviews_active_votes ON reviews (cached_votes_up DESC, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_reviews_book_active ON reviews (book_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_reviews_user_active ON reviews (user_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE comments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    review_id BIGINT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL,
    parent_id BIGINT,
    comment TEXT NOT NULL,
    cached_votes_up INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_comments_review_created ON comments (review_id, created_at ASC);

CREATE TABLE votes (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('review', 'comment', 'collection_book')),
    target_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_votes_user_target UNIQUE (user_id, target_type, target_id)
);

-- +goose Down
DROP TABLE IF EXISTS votes;
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS reviews;
