-- name: SearchChatUsers :many
SELECT id, name, slug, avatar_url
FROM users
WHERE id <> $1
  AND ($2::text = '' OR name ILIKE $2 ESCAPE '\' OR slug ILIKE $2 ESCAPE '\')
ORDER BY id DESC
LIMIT $3;
