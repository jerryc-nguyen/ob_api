-- +goose Up
CREATE TABLE comment_mentions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    comment_id BIGINT NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
    mentioned_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_comment_mentions UNIQUE (comment_id, mentioned_user_id)
);

CREATE INDEX idx_comment_mentions_user
    ON comment_mentions (mentioned_user_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_comment_mentions_user;
DROP TABLE IF EXISTS comment_mentions;
