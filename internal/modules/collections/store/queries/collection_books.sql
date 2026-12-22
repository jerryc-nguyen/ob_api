-- name: ListCollectionBooks :many
SELECT * FROM collection_books
WHERE collection_id = $1
ORDER BY votes_count DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountCollectionBooks :one
SELECT COUNT(*) FROM collection_books
WHERE collection_id = $1;

-- name: GetCollectionBook :one
SELECT * FROM collection_books
WHERE collection_id = $1 AND book_id = $2
LIMIT 1;

-- name: CreateCollectionBook :one
INSERT INTO collection_books (
    collection_id,
    book_id
) VALUES (
    $1, $2
)
RETURNING *;

-- name: DeleteCollectionBookByID :exec
DELETE FROM collection_books WHERE id = $1;

-- name: GetCollectionBookByID :one
SELECT * FROM collection_books WHERE id = $1 LIMIT 1;

-- name: UpdateCollectionBookVotesCount :exec
UPDATE collection_books
SET votes_count = $2,
    updated_at = now()
WHERE id = $1;
