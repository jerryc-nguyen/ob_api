-- name: UpsertSearchDocument :one
INSERT INTO search_documents (
    entity_type,
    entity_id,
    slug,
    title,
    subtitle,
    body,
    search_text,
    tsv,
    popularity_score,
    metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    to_tsvector('simple', $7),
    $8, $9
)
ON CONFLICT (entity_type, entity_id) DO UPDATE SET
    slug = EXCLUDED.slug,
    title = EXCLUDED.title,
    subtitle = EXCLUDED.subtitle,
    body = EXCLUDED.body,
    search_text = EXCLUDED.search_text,
    tsv = to_tsvector('simple', EXCLUDED.search_text),
    popularity_score = EXCLUDED.popularity_score,
    metadata = EXCLUDED.metadata,
    updated_at = now()
RETURNING *;

-- name: DeleteSearchDocument :exec
DELETE FROM search_documents
WHERE entity_type = $1 AND entity_id = $2;

-- name: SearchDocumentsByType :many
SELECT * FROM search_documents
WHERE entity_type = $1
  AND (
      search_text ILIKE '%' || sqlc.arg(query)::text || '%'
      OR tsv @@ plainto_tsquery('simple', sqlc.arg(query)::text)
  )
ORDER BY popularity_score DESC, created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountSearchDocumentsByType :one
SELECT COUNT(*) FROM search_documents
WHERE entity_type = $1
  AND (
      search_text ILIKE '%' || sqlc.arg(query)::text || '%'
      OR tsv @@ plainto_tsquery('simple', sqlc.arg(query)::text)
  );
