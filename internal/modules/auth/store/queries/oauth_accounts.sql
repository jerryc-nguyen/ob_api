-- name: GetOAuthAccountByProviderUID :one
SELECT * FROM oauth_accounts
WHERE provider = $1 AND uid = $2
LIMIT 1;

-- name: CreateOAuthAccount :one
INSERT INTO oauth_accounts (
    user_id,
    provider,
    uid,
    email,
    oauth_name,
    oauth_avatar
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;
