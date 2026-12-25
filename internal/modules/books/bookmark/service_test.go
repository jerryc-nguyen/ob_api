package bookmark_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/bookmark"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type fakeTxMgr struct {
	txCount int
}

func (f *fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	f.txCount++
	return fn(ctx, nil)
}

type fakeUserBookStore struct {
	activeByKey     map[[2]int64]gen.UserBook
	created         []gen.CreateUserBookParams
	ownersIncrement map[int64]int32
	createErr       error
	getErr          error
}

func newFakeUserBookStore() *fakeUserBookStore {
	return &fakeUserBookStore{
		activeByKey:     make(map[[2]int64]gen.UserBook),
		ownersIncrement: make(map[int64]int32),
	}
}

func (f *fakeUserBookStore) GetActiveUserBookByUserAndBook(ctx context.Context, arg gen.GetActiveUserBookByUserAndBookParams) (gen.GetActiveUserBookByUserAndBookRow, error) {
	if f.getErr != nil {
		return gen.GetActiveUserBookByUserAndBookRow{}, f.getErr
	}
	ub, ok := f.activeByKey[[2]int64{arg.UserID, arg.BookID}]
	if !ok {
		return gen.GetActiveUserBookByUserAndBookRow{}, pgx.ErrNoRows
	}
	return gen.GetActiveUserBookByUserAndBookRow{
		UserBookID: ub.ID,
		UserID:     ub.UserID,
		BookID:     ub.BookID,
	}, nil
}

func (f *fakeUserBookStore) CreateUserBook(ctx context.Context, arg gen.CreateUserBookParams) (gen.UserBook, error) {
	if f.createErr != nil {
		return gen.UserBook{}, f.createErr
	}
	f.created = append(f.created, arg)
	ub := gen.UserBook{
		ID:                    int64(len(f.created)),
		UserID:                arg.UserID,
		BookID:                arg.BookID,
		UserUploadedImageUrls: arg.UserUploadedImageUrls,
	}
	f.activeByKey[[2]int64{arg.UserID, arg.BookID}] = ub
	return ub, nil
}

func (f *fakeUserBookStore) IncrementBookOwnersCount(ctx context.Context, arg gen.IncrementBookOwnersCountParams) (gen.Book, error) {
	f.ownersIncrement[arg.ID] += arg.OwnersCount
	return gen.Book{ID: arg.ID, OwnersCount: f.ownersIncrement[arg.ID]}, nil
}

func authedCtx(userID int64) context.Context {
	return contracts.WithActor(context.Background(), contracts.Actor{UserID: userID, Role: "owner"})
}

func newTestService(store *fakeUserBookStore, txMgr *fakeTxMgr, toggler contracts.ShelfToggler) *bookmark.Service {
	svc := bookmark.NewService(store, func(tx pgx.Tx) bookmark.UserBookStore {
		return store
	}, txMgr)
	svc.SetShelfToggler(toggler)
	return svc
}

func TestBookmarkService_Toggle(t *testing.T) {
	t.Run("creates user_book and increments owners_count when saved and not yet in library", func(t *testing.T) {
		store := newFakeUserBookStore()
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			res: contracts.ShelfToggleResult{Saved: true, BooksCount: 3},
		})

		res, err := svc.Toggle(authedCtx(8), 191926, "nhung-cuon-sach-ve-tinh-yeu-hay-nhat")
		require.NoError(t, err)
		require.True(t, res.Saved)
		require.Equal(t, int32(3), res.BooksCount)

		require.Len(t, store.created, 1)
		require.Equal(t, int64(8), store.created[0].UserID)
		require.Equal(t, int64(191926), store.created[0].BookID)
		require.NotNil(t, store.created[0].UserUploadedImageUrls)
		require.Empty(t, store.created[0].UserUploadedImageUrls)
		require.Equal(t, int32(1), store.ownersIncrement[191926])
		require.Equal(t, 1, txMgr.txCount)
	})

	t.Run("is idempotent when book is already in user library", func(t *testing.T) {
		store := newFakeUserBookStore()
		store.activeByKey[[2]int64{8, 191926}] = gen.UserBook{ID: 99, UserID: 8, BookID: 191926}
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			res: contracts.ShelfToggleResult{Saved: true, BooksCount: 4},
		})

		res, err := svc.Toggle(authedCtx(8), 191926, "yeu-thich")
		require.NoError(t, err)
		require.True(t, res.Saved)

		require.Empty(t, store.created)
		require.Zero(t, store.ownersIncrement[191926])
		require.Zero(t, txMgr.txCount)
	})

	t.Run("handles concurrent unique violation 23505 without incrementing owners_count", func(t *testing.T) {
		store := newFakeUserBookStore()
		store.createErr = &pgconn.PgError{Code: "23505", ConstraintName: "idx_user_books_active_unique"}
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			res: contracts.ShelfToggleResult{Saved: true, BooksCount: 2},
		})

		res, err := svc.Toggle(authedCtx(8), 191926, "yeu-thich")
		require.NoError(t, err)
		require.True(t, res.Saved)
		require.Zero(t, store.ownersIncrement[191926])
	})

	t.Run("keeps user_book untouched when un-bookmarking", func(t *testing.T) {
		store := newFakeUserBookStore()
		store.activeByKey[[2]int64{8, 191926}] = gen.UserBook{ID: 99, UserID: 8, BookID: 191926}
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			res: contracts.ShelfToggleResult{Saved: false, BooksCount: 2},
		})

		res, err := svc.Toggle(authedCtx(8), 191926, "yeu-thich")
		require.NoError(t, err)
		require.False(t, res.Saved)
		require.Empty(t, store.created)
		require.Zero(t, store.ownersIncrement[191926])
		require.Zero(t, txMgr.txCount)
		_, stillExists := store.activeByKey[[2]int64{8, 191926}]
		require.True(t, stillExists)
	})

	t.Run("does not touch user_books when shelfToggler fails", func(t *testing.T) {
		store := newFakeUserBookStore()
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			err: apperr.NotFound("Không tìm thấy sách", errors.New("not found")),
		})

		_, err := svc.Toggle(authedCtx(8), 191926, "yeu-thich")
		require.Error(t, err)
		require.Empty(t, store.created)
		require.Zero(t, store.ownersIncrement[191926])
		require.Zero(t, txMgr.txCount)
	})

	t.Run("requires authenticated actor", func(t *testing.T) {
		store := newFakeUserBookStore()
		txMgr := &fakeTxMgr{}
		svc := newTestService(store, txMgr, stubShelfToggler{
			res: contracts.ShelfToggleResult{Saved: true, BooksCount: 1},
		})

		_, err := svc.Toggle(context.Background(), 191926, "yeu-thich")
		require.Error(t, err)
		require.Empty(t, store.created)
	})
}
