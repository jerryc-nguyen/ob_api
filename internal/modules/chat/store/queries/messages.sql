-- name: ListMessagesBefore :many
SELECT id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
       client_msg_id, deleted_at, created_at, updated_at
FROM messages
WHERE conversation_id = $1
  AND id > $2
  AND ($3::bigint = 0 OR id < $3)
ORDER BY id DESC
LIMIT $4;

-- name: ListMessagesAfter :many
SELECT id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
       client_msg_id, deleted_at, created_at, updated_at
FROM messages
WHERE conversation_id = $1
  AND id > $2
  AND id > $3
ORDER BY id ASC
LIMIT $4;

-- name: GetMessageByID :one
SELECT id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
       client_msg_id, deleted_at, created_at, updated_at
FROM messages
WHERE id = $1 AND conversation_id = $2;

-- name: GetMessageByClientMsgID :one
SELECT id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
       client_msg_id, deleted_at, created_at, updated_at
FROM messages
WHERE conversation_id = $1 AND sender_id = $2 AND client_msg_id = $3;

-- name: InsertMessage :one
INSERT INTO messages (conversation_id, sender_id, kind, body, reply_to_message_id, meta, client_msg_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (conversation_id, sender_id, client_msg_id)
WHERE client_msg_id IS NOT NULL AND sender_id IS NOT NULL
DO NOTHING
RETURNING id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
          client_msg_id, deleted_at, created_at, updated_at;

-- name: SoftDeleteMessage :one
UPDATE messages
SET deleted_at = now(),
    body = '',
    meta = '{}'::jsonb,
    updated_at = now()
WHERE id = $1 AND conversation_id = $2 AND sender_id = $3 AND deleted_at IS NULL
RETURNING id, conversation_id, sender_id, kind, body, reply_to_message_id, meta,
          client_msg_id, deleted_at, created_at, updated_at;
