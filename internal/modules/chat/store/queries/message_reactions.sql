-- name: GetMessageReactionByUser :one
SELECT id, message_id, user_id, emoji, created_at, updated_at
FROM message_reactions
WHERE message_id = $1 AND user_id = $2;

-- name: UpsertMessageReaction :one
INSERT INTO message_reactions (message_id, user_id, emoji)
VALUES ($1, $2, $3)
ON CONFLICT (message_id, user_id)
DO UPDATE SET emoji = EXCLUDED.emoji,
              updated_at = now()
RETURNING id, message_id, user_id, emoji, created_at, updated_at;

-- name: DeleteMessageReaction :exec
DELETE FROM message_reactions
WHERE message_id = $1 AND user_id = $2;

-- name: ListMessageReactionsByMessageIDs :many
SELECT id, message_id, user_id, emoji, created_at, updated_at
FROM message_reactions
WHERE message_id = ANY($1::bigint[])
ORDER BY created_at ASC, id ASC;
