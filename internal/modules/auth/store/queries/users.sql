-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 LIMIT 1;

-- name: GetUsersByIDs :many
SELECT * FROM users WHERE id = ANY($1::bigint[]);

-- name: GetUserBySlug :one
SELECT * FROM users WHERE slug = $1 LIMIT 1;

-- name: GetUserByLowerEmail :one
SELECT * FROM users WHERE email <> '' AND LOWER(email) = LOWER($1) LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (
    email,
    name,
    slug,
    avatar_url,
    role
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: TouchUserSignIn :one
UPDATE users
SET
    sign_in_count = sign_in_count + 1,
    last_sign_in_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: GetUsersBySlugs :many
SELECT * FROM users
WHERE slug = ANY($1::text[]);

-- name: SearchUsersByQuery :many
SELECT * FROM users
WHERE name <> ''
  AND slug <> ''
  AND (
    sqlc.arg('query')::text = ''
    OR name ILIKE '%' || sqlc.arg('query')::text || '%'
    OR slug ILIKE '%' || sqlc.arg('query')::text || '%'
  )
ORDER BY
  CASE WHEN LOWER(name) LIKE LOWER(sqlc.arg('query')::text) || '%' THEN 0 ELSE 1 END,
  sign_in_count DESC,
  id ASC
LIMIT sqlc.arg('limit_count');
