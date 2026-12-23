-- name: UpsertUploadedImage :one
INSERT INTO uploaded_images (
    user_id,
    folder,
    s3_key,
    s3_url,
    file_name,
    file_size,
    content_type,
    width,
    height,
    status
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending'
)
ON CONFLICT (s3_key) DO UPDATE
SET
    s3_url = EXCLUDED.s3_url,
    file_name = EXCLUDED.file_name,
    file_size = EXCLUDED.file_size,
    content_type = EXCLUDED.content_type,
    width = EXCLUDED.width,
    height = EXCLUDED.height,
    updated_at = now()
RETURNING *;

-- name: ListAttachedUploadIDs :many
SELECT id
FROM uploaded_images
WHERE attachable_type = $1
  AND attachable_id = $2
  AND status = 'attached'
ORDER BY id ASC;

-- name: AttachUploadedImages :exec
UPDATE uploaded_images
SET attachable_type = $2,
    attachable_id = $3,
    status = 'attached',
    updated_at = now()
WHERE user_id = $1
  AND id = ANY($4::bigint[]);

-- name: MarkOrphanedUploadedImages :exec
UPDATE uploaded_images
SET status = 'orphaned',
    updated_at = now()
WHERE user_id = $1
  AND attachable_type = $2
  AND attachable_id = $3
  AND status = 'attached'
  AND NOT (id = ANY($4::bigint[]));
