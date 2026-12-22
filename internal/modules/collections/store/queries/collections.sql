-- name: ListPublicCollections :many
SELECT * FROM collections
WHERE is_default = false AND books_count > 0
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountPublicCollections :one
SELECT COUNT(*) FROM collections
WHERE is_default = false AND books_count > 0;

-- name: ListCollectionsByOwnerID :many
SELECT * FROM collections
WHERE owner_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountCollectionsByOwnerID :one
SELECT COUNT(*) FROM collections
WHERE owner_id = $1;

-- name: GetCollectionByID :one
SELECT * FROM collections WHERE id = $1 LIMIT 1;

-- name: GetCollectionBySlug :one
SELECT * FROM collections WHERE slug = $1 LIMIT 1;

-- name: GetCollectionBySlugAndOwner :one
SELECT * FROM collections WHERE slug = $1 AND owner_id = $2 LIMIT 1;

-- name: CreateCollection :one
INSERT INTO collections (
    owner_id,
    name,
    slug,
    description,
    collection_type,
    is_default
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: SyncCollectionBooksCount :one
UPDATE collections
SET books_count = (
        SELECT COUNT(*) FROM collection_books WHERE collection_id = $1
    ),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListCollectionsByBookID :many
SELECT DISTINCT c.*
FROM collections c
INNER JOIN collection_books cb ON cb.collection_id = c.id
WHERE c.is_default = false AND cb.book_id = $1
ORDER BY c.books_count DESC, c.id ASC
LIMIT $2;
