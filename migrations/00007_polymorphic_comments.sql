-- +goose Up
ALTER TABLE comments
    ADD COLUMN commentable_type TEXT NOT NULL DEFAULT 'Post',
    ADD COLUMN commentable_id BIGINT;

UPDATE comments
SET commentable_id = review_id
WHERE commentable_id IS NULL;

ALTER TABLE comments
    ALTER COLUMN commentable_id SET NOT NULL;

DROP INDEX IF EXISTS idx_comments_review_created;

ALTER TABLE comments
    DROP CONSTRAINT IF EXISTS comments_review_id_fkey,
    DROP COLUMN review_id;

UPDATE comments c
SET parent_id = NULL
WHERE parent_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM comments p WHERE p.id = c.parent_id);

ALTER TABLE comments
    ADD CONSTRAINT fk_comments_parent
    FOREIGN KEY (parent_id) REFERENCES comments(id) ON DELETE CASCADE;

CREATE INDEX idx_comments_target_top
    ON comments (commentable_type, commentable_id, created_at DESC, id DESC)
    WHERE parent_id IS NULL;

CREATE INDEX idx_comments_target_votes
    ON comments (commentable_type, commentable_id, cached_votes_up DESC, created_at DESC, id DESC)
    WHERE parent_id IS NULL;

CREATE INDEX idx_comments_parent_created
    ON comments (parent_id, created_at ASC, id ASC)
    WHERE parent_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_comments_parent_created;
DROP INDEX IF EXISTS idx_comments_target_votes;
DROP INDEX IF EXISTS idx_comments_target_top;

ALTER TABLE comments
    DROP CONSTRAINT IF EXISTS fk_comments_parent;

ALTER TABLE comments
    ADD COLUMN review_id BIGINT;

UPDATE comments
SET review_id = commentable_id
WHERE commentable_type = 'Post';

DELETE FROM comments WHERE review_id IS NULL;

ALTER TABLE comments
    ALTER COLUMN review_id SET NOT NULL,
    ADD CONSTRAINT comments_review_id_fkey FOREIGN KEY (review_id) REFERENCES reviews(id) ON DELETE CASCADE,
    DROP COLUMN commentable_type,
    DROP COLUMN commentable_id;

CREATE INDEX idx_comments_review_created ON comments (review_id, created_at ASC);
