-- name: ListTopCommentsNewest :many
SELECT * FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2
  AND parent_id IS NULL
ORDER BY created_at DESC, id DESC
LIMIT $3 OFFSET $4;

-- name: ListTopCommentsOldest :many
SELECT * FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2
  AND parent_id IS NULL
ORDER BY created_at ASC, id ASC
LIMIT $3 OFFSET $4;

-- name: ListTopCommentsTop :many
SELECT * FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2
  AND parent_id IS NULL
ORDER BY cached_votes_up DESC, created_at DESC, id DESC
LIMIT $3 OFFSET $4;

-- name: CountTopComments :one
SELECT COUNT(*) FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2
  AND parent_id IS NULL;

-- name: CountAllComments :one
SELECT COUNT(*) FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2;

-- name: ListRepliesByParentIDs :many
SELECT * FROM comments
WHERE parent_id = ANY($1::bigint[])
ORDER BY created_at ASC, id ASC;

-- name: GetCommentByID :one
SELECT * FROM comments
WHERE id = $1
LIMIT 1;

-- name: CreateComment :one
INSERT INTO comments (
    commentable_type,
    commentable_id,
    user_id,
    parent_id,
    comment
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: UpdateCommentBody :one
UPDATE comments
SET comment = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteCommentByID :exec
DELETE FROM comments
WHERE id = $1;

-- name: ListUserVotedCommentIDs :many
SELECT target_id FROM votes
WHERE user_id = $1
  AND target_type = 'comment'
  AND target_id = ANY($2::bigint[]);

-- name: ListThreadParticipantUserIDs :many
SELECT DISTINCT user_id FROM comments
WHERE commentable_type = $1
  AND commentable_id = $2
  AND user_id > 0
LIMIT $3;

-- name: ListMentionsByCommentIDs :many
SELECT comment_id, mentioned_user_id FROM comment_mentions
WHERE comment_id = ANY($1::bigint[])
ORDER BY id ASC;

-- name: DeleteMentionsByCommentID :exec
DELETE FROM comment_mentions
WHERE comment_id = $1;

-- name: InsertCommentMention :exec
INSERT INTO comment_mentions (comment_id, mentioned_user_id)
VALUES ($1, $2)
ON CONFLICT (comment_id, mentioned_user_id) DO NOTHING;
