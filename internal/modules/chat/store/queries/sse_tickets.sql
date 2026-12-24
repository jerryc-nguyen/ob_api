-- name: DeleteExpiredSSETicketsForUser :exec
DELETE FROM chat_sse_tickets
WHERE user_id = $1 AND expires_at < now() - interval '5 minutes';

-- name: CreateSSETicket :one
INSERT INTO chat_sse_tickets (ticket, user_id, expires_at)
VALUES ($1, $2, $3)
RETURNING ticket, expires_at;

-- name: ConsumeSSETicket :one
UPDATE chat_sse_tickets
SET used_at = now()
WHERE ticket = $1 AND used_at IS NULL AND expires_at > now()
RETURNING user_id;
