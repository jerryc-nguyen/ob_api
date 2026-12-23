package uploads

import (
	"context"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/uploads/service"
)

type PublicUploadTracker struct {
	svc *service.Service
}

func NewPublicUploadTracker(svc *service.Service) *PublicUploadTracker {
	return &PublicUploadTracker{svc: svc}
}

func (p *PublicUploadTracker) SyncAttachments(ctx context.Context, tx pgx.Tx, userID int64, attachableType string, attachableID int64, uploadIDs []int64) error {
	return p.svc.SyncAttachments(ctx, tx, userID, attachableType, attachableID, uploadIDs)
}

var _ contracts.UploadTracker = (*PublicUploadTracker)(nil)
