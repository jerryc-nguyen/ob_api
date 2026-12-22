package service

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type ToggleBookResult struct {
	Added      bool
	BooksCount int32
}

func (s *Service) ToggleBook(ctx context.Context, slug string, bookID int64) (ToggleBookResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ToggleBookResult{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	col, err := s.queries.GetCollectionBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ToggleBookResult{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		return ToggleBookResult{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}
	if col.OwnerID != actor.UserID {
		return ToggleBookResult{}, apperr.Forbidden("Bạn không có quyền sửa bộ sưu tập này", nil)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, strconv.FormatInt(bookID, 10))
	if err != nil {
		return ToggleBookResult{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	var res ToggleBookResult
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		existing, err := qtx.GetCollectionBook(ctx, gen.GetCollectionBookParams{
			CollectionID: col.ID,
			BookID:       book.ID,
		})
		if err == nil {
			if err := qtx.DeleteCollectionBookByID(ctx, existing.ID); err != nil {
				return err
			}
			res.Added = false
		} else if errors.Is(err, pgx.ErrNoRows) {
			if _, err := qtx.CreateCollectionBook(ctx, gen.CreateCollectionBookParams{
				CollectionID: col.ID,
				BookID:       book.ID,
			}); err != nil {
				return err
			}
			res.Added = true
		} else {
			return err
		}

		synced, err := qtx.SyncCollectionBooksCount(ctx, col.ID)
		if err != nil {
			return err
		}
		res.BooksCount = synced.BooksCount
		return s.enqueueSearchUpsert(ctx, tx, synced)
	})
	if err != nil {
		return ToggleBookResult{}, apperr.Internal("Không thể cập nhật bộ sưu tập", err)
	}

	return res, nil
}
