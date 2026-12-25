package library

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/apperr"
)

func (s *Service) DeleteMyBook(ctx context.Context, userBookID int64) error {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	row, err := s.queries.GetActiveUserBookByID(ctx, userBookID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Không tìm thấy sách", err)
		}
		return apperr.Internal("Không thể tải thông tin sách", err)
	}
	if row.UserID != actor.UserID {
		return apperr.Forbidden("Bạn không có quyền xóa sách này", nil)
	}

	if s.shelfBookRemover != nil {
		if err := s.shelfBookRemover.RemoveBookFromAllUserShelves(ctx, actor.UserID, row.BookID); err != nil {
			return err
		}
	}

	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		if _, err := qtx.SoftDeleteUserBook(ctx, userBookID); err != nil {
			return err
		}
		_, err := qtx.DecrementBookOwnersCount(ctx, row.BookID)
		return err
	})
	if err != nil {
		return apperr.Internal("Không thể xóa sách khỏi thư viện", err)
	}
	return nil
}
