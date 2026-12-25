package bookmark

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/db"
)

var errAlreadyInLibrary = errors.New("book already in user library")

// UserBookStore is the minimal persistence subset needed by the bookmark feature.
type UserBookStore interface {
	GetActiveUserBookByUserAndBook(ctx context.Context, arg gen.GetActiveUserBookByUserAndBookParams) (gen.GetActiveUserBookByUserAndBookRow, error)
	CreateUserBook(ctx context.Context, arg gen.CreateUserBookParams) (gen.UserBook, error)
	IncrementBookOwnersCount(ctx context.Context, arg gen.IncrementBookOwnersCountParams) (gen.Book, error)
}

type TxStoreFn func(tx pgx.Tx) UserBookStore

type Service struct {
	queries       UserBookStore
	withTxQueries TxStoreFn
	txMgr         db.TxManager
	shelfToggler  contracts.ShelfToggler
}

func NewService(queries UserBookStore, withTxQueries TxStoreFn, txMgr db.TxManager) *Service {
	return &Service{
		queries:       queries,
		withTxQueries: withTxQueries,
		txMgr:         txMgr,
	}
}

func (s *Service) SetShelfToggler(t contracts.ShelfToggler) {
	s.shelfToggler = t
}

func (s *Service) Toggle(ctx context.Context, bookID int64, shelfSlug string) (contracts.ShelfToggleResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return contracts.ShelfToggleResult{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}
	if s.shelfToggler == nil {
		return contracts.ShelfToggleResult{}, apperr.Internal("Chức năng lưu sách chưa sẵn sàng", nil)
	}
	slug := strings.TrimSpace(shelfSlug)
	if slug == "" || bookID <= 0 {
		return contracts.ShelfToggleResult{}, apperr.Validation("Thông tin lưu sách không hợp lệ", nil)
	}

	res, err := s.shelfToggler.ToggleBook(ctx, slug, bookID)
	if err != nil {
		return contracts.ShelfToggleResult{}, err
	}

	if res.Saved {
		if err := s.ensureUserBook(ctx, actor.UserID, bookID); err != nil {
			return contracts.ShelfToggleResult{}, err
		}
	}

	return res, nil
}

func (s *Service) ensureUserBook(ctx context.Context, userID, bookID int64) error {
	if s.queries == nil || s.withTxQueries == nil || s.txMgr == nil {
		return apperr.Internal("Chức năng thư viện chưa sẵn sàng", nil)
	}

	_, err := s.queries.GetActiveUserBookByUserAndBook(ctx, gen.GetActiveUserBookByUserAndBookParams{
		UserID: userID,
		BookID: bookID,
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return apperr.Internal("Không thể kiểm tra thư viện", err)
	}

	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		_, err := qtx.CreateUserBook(ctx, gen.CreateUserBookParams{
			UserID:                userID,
			BookID:                bookID,
			UserUploadedImageUrls: []string{},
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				// Return sentinel so WithTx rolls back the aborted PG transaction cleanly.
				return errAlreadyInLibrary
			}
			return err
		}

		_, err = qtx.IncrementBookOwnersCount(ctx, gen.IncrementBookOwnersCountParams{
			ID:          bookID,
			OwnersCount: 1,
		})
		return err
	})
	if errors.Is(err, errAlreadyInLibrary) {
		return nil
	}
	if err != nil {
		return apperr.Internal("Không thể thêm sách vào thư viện", err)
	}
	return nil
}
