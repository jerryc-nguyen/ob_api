package contracts

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// UploadTracker synchronizes uploaded_images attachment state within a caller's transaction.
type UploadTracker interface {
	SyncAttachments(ctx context.Context, tx pgx.Tx, userID int64, attachableType string, attachableID int64, uploadIDs []int64) error
}
