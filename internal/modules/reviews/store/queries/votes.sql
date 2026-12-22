-- name: GetVote :one
SELECT * FROM votes
WHERE user_id = $1 AND target_type = $2 AND target_id = $3
LIMIT 1;

-- name: CreateVote :one
INSERT INTO votes (
    user_id,
    target_type,
    target_id
) VALUES (
    $1, $2, $3
)
RETURNING *;

-- name: DeleteVoteByID :exec
DELETE FROM votes WHERE id = $1;

-- name: CountVotesByTarget :one
SELECT COUNT(*)::integer FROM votes
WHERE target_type = $1 AND target_id = $2;
