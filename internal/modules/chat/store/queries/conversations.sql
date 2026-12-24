-- name: GetConversationByDirectKey :one
SELECT id, kind, direct_key, title, avatar_url, description, book_id, join_code, creator_id,
       last_message_id, last_message_preview, last_message_at, members_count, created_at, updated_at
FROM conversations
WHERE direct_key = $1;

-- name: CreateDirectConversation :one
INSERT INTO conversations (kind, direct_key, creator_id, members_count)
VALUES ('direct', $1, $2, 2)
ON CONFLICT (direct_key) DO NOTHING
RETURNING id, kind, direct_key, title, avatar_url, description, book_id, join_code, creator_id,
          last_message_id, last_message_preview, last_message_at, members_count, created_at, updated_at;

-- name: UpsertConversationMember :exec
INSERT INTO conversation_members (conversation_id, user_id, role, status)
VALUES ($1, $2, $3, 'active')
ON CONFLICT (conversation_id, user_id) DO UPDATE SET
    status = 'active',
    left_at = NULL,
    updated_at = now();

-- name: GetConversationMember :one
SELECT id, conversation_id, user_id, role, status, last_read_message_id, last_read_at,
       cleared_before_message_id, muted_until, joined_at, left_at, created_at, updated_at
FROM conversation_members
WHERE conversation_id = $1 AND user_id = $2;

-- name: ListActiveMemberUserIDs :many
SELECT user_id
FROM conversation_members
WHERE conversation_id = $1 AND status = 'active';

-- name: CountTotalUnreadConversations :one
SELECT COUNT(*)::bigint
FROM conversations c
JOIN conversation_members cm ON cm.conversation_id = c.id
WHERE cm.user_id = $1
  AND cm.status = 'active'
  AND (cm.muted_until IS NULL OR cm.muted_until <= now())
  AND EXISTS (
      SELECT 1
      FROM messages m
      WHERE m.conversation_id = c.id
        AND m.id > GREATEST(cm.last_read_message_id, cm.cleared_before_message_id)
        AND m.sender_id IS DISTINCT FROM cm.user_id
        AND m.deleted_at IS NULL
  );

-- name: ListConversationsForUser :many
SELECT c.id, c.kind, c.direct_key, c.title, c.avatar_url, c.description, c.book_id,
       c.join_code, c.creator_id, c.last_message_id,
       CASE
           WHEN COALESCE(c.last_message_id, 0) <= cm.cleared_before_message_id THEN ''
           ELSE c.last_message_preview
       END AS last_message_preview,
       CASE
           WHEN COALESCE(c.last_message_id, 0) <= cm.cleared_before_message_id THEN NULL
           ELSE c.last_message_at
       END AS last_message_at,
       c.members_count, c.created_at, c.updated_at,
       cm.last_read_message_id, cm.cleared_before_message_id, cm.muted_until,
       (
           SELECT COUNT(*)::bigint
           FROM messages m
           WHERE m.conversation_id = c.id
             AND m.id > GREATEST(cm.last_read_message_id, cm.cleared_before_message_id)
             AND m.sender_id IS DISTINCT FROM cm.user_id
             AND m.deleted_at IS NULL
       ) AS unread_count,
       COALESCE((
           SELECT MAX(peer.last_read_message_id)
           FROM conversation_members peer
           WHERE peer.conversation_id = c.id
             AND peer.user_id <> cm.user_id
             AND peer.status = 'active'
       ), 0)::bigint AS peer_last_read_message_id
FROM conversations c
JOIN conversation_members cm ON cm.conversation_id = c.id
WHERE cm.user_id = $1
  AND cm.status = 'active'
  AND ($2::timestamptz IS NULL OR (COALESCE(c.last_message_at, c.created_at), c.id) < ($2::timestamptz, $3::bigint))
  AND (
      $5::text = ''
      OR c.title ILIKE $5 ESCAPE '\'
      OR c.last_message_preview ILIKE $5 ESCAPE '\'
      OR EXISTS (
          SELECT 1
          FROM conversation_members pm
          JOIN users pu ON pu.id = pm.user_id
          WHERE pm.conversation_id = c.id
            AND pm.user_id <> $1
            AND pm.status = 'active'
            AND (pu.name ILIKE $5 ESCAPE '\' OR pu.slug ILIKE $5 ESCAPE '\')
      )
  )
  AND (
      $6::boolean = false
      OR EXISTS (
          SELECT 1
          FROM messages m
          WHERE m.conversation_id = c.id
            AND m.id > GREATEST(cm.last_read_message_id, cm.cleared_before_message_id)
            AND m.sender_id IS DISTINCT FROM cm.user_id
            AND m.deleted_at IS NULL
      )
  )
ORDER BY COALESCE(c.last_message_at, c.created_at) DESC, c.id DESC
LIMIT $4;

-- name: UpdateConversationLastMessage :exec
UPDATE conversations
SET last_message_id = $2,
    last_message_preview = $3,
    last_message_at = $4,
    updated_at = now()
WHERE id = $1;

-- name: MarkConversationRead :one
UPDATE conversation_members
SET last_read_message_id = GREATEST(last_read_message_id, $3),
    last_read_at = now(),
    updated_at = now()
WHERE conversation_id = $1 AND user_id = $2 AND status = 'active'
RETURNING last_read_message_id;

-- name: ClearConversationHistory :one
UPDATE conversation_members cm
SET cleared_before_message_id = GREATEST(cm.cleared_before_message_id, COALESCE(c.last_message_id, 0)),
    last_read_message_id = GREATEST(cm.last_read_message_id, COALESCE(c.last_message_id, 0)),
    last_read_at = now(),
    updated_at = now()
FROM conversations c
WHERE c.id = cm.conversation_id
  AND cm.conversation_id = $1
  AND cm.user_id = $2
  AND cm.status = 'active'
RETURNING cm.cleared_before_message_id;

-- name: SetConversationMuted :one
UPDATE conversation_members
SET muted_until = $3,
    updated_at = now()
WHERE conversation_id = $1 AND user_id = $2 AND status = 'active'
RETURNING muted_until;
