package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type fakeTxMgr struct{}

func (f fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeUserReader struct {
	users map[int64]contracts.UserSummary
}

func (f fakeUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return contracts.UserSummary{}, apperr.NotFound("not found", nil)
}
func (f fakeUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	out := make(map[int64]contracts.UserSummary)
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}
func (f fakeUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	for _, u := range f.users {
		if u.Slug == slug {
			return u, nil
		}
	}
	return contracts.UserSummary{}, apperr.NotFound("not found", nil)
}

type fakeBookReader struct {
	books map[int64]contracts.BookSummary
}

func (f fakeBookReader) GetBySlugOrID(ctx context.Context, slugOrID string) (contracts.BookSummary, error) {
	for _, b := range f.books {
		if b.Slug == slugOrID || slugOrID == "10" && b.ID == 10 {
			return b, nil
		}
	}
	return contracts.BookSummary{}, apperr.NotFound("not found", nil)
}
func (f fakeBookReader) GetByProductKey(ctx context.Context, key string) (contracts.BookSummary, error) {
	return contracts.BookSummary{}, apperr.NotFound("not found", nil)
}
func (f fakeBookReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.BookSummary, error) {
	out := make(map[int64]contracts.BookSummary)
	for _, id := range ids {
		if b, ok := f.books[id]; ok {
			out[id] = b
		}
	}
	return out, nil
}

type memColQuerier struct {
	nextColID int64
	nextCBID  int64
	cols      map[int64]gen.Collection
	cbs       map[int64]gen.CollectionBook
}

func newMemColQuerier() *memColQuerier {
	return &memColQuerier{
		nextColID: 1,
		nextCBID:  1,
		cols:      make(map[int64]gen.Collection),
		cbs:       make(map[int64]gen.CollectionBook),
	}
}

func (m *memColQuerier) CountPublicCollections(ctx context.Context) (int64, error) {
	var c int64
	for _, col := range m.cols {
		if !col.IsDefault && col.BooksCount > 0 {
			c++
		}
	}
	return c, nil
}
func (m *memColQuerier) ListPublicCollections(ctx context.Context, arg gen.ListPublicCollectionsParams) ([]gen.Collection, error) {
	var out []gen.Collection
	for _, col := range m.cols {
		if !col.IsDefault && col.BooksCount > 0 {
			out = append(out, col)
		}
	}
	return out, nil
}
func (m *memColQuerier) CountCollectionsByOwnerID(ctx context.Context, ownerID int64) (int64, error) {
	var c int64
	for _, col := range m.cols {
		if col.OwnerID == ownerID {
			c++
		}
	}
	return c, nil
}
func (m *memColQuerier) ListCollectionsByOwnerID(ctx context.Context, arg gen.ListCollectionsByOwnerIDParams) ([]gen.Collection, error) {
	var out []gen.Collection
	for _, col := range m.cols {
		if col.OwnerID == arg.OwnerID {
			out = append(out, col)
		}
	}
	return out, nil
}
func (m *memColQuerier) GetCollectionByID(ctx context.Context, id int64) (gen.Collection, error) {
	c, ok := m.cols[id]
	if !ok {
		return gen.Collection{}, pgx.ErrNoRows
	}
	return c, nil
}
func (m *memColQuerier) GetCollectionBySlug(ctx context.Context, slug string) (gen.Collection, error) {
	for _, c := range m.cols {
		if c.Slug == slug {
			return c, nil
		}
	}
	return gen.Collection{}, pgx.ErrNoRows
}
func (m *memColQuerier) GetCollectionBySlugAndOwner(ctx context.Context, arg gen.GetCollectionBySlugAndOwnerParams) (gen.Collection, error) {
	for _, c := range m.cols {
		if c.Slug == arg.Slug && c.OwnerID == arg.OwnerID {
			return c, nil
		}
	}
	return gen.Collection{}, pgx.ErrNoRows
}
func (m *memColQuerier) CreateCollection(ctx context.Context, arg gen.CreateCollectionParams) (gen.Collection, error) {
	id := m.nextColID
	m.nextColID++
	col := gen.Collection{
		ID:             id,
		OwnerID:        arg.OwnerID,
		Name:           arg.Name,
		Slug:           arg.Slug,
		Description:    arg.Description,
		CollectionType: arg.CollectionType,
		IsDefault:      arg.IsDefault,
		CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	m.cols[id] = col
	return col, nil
}
func (m *memColQuerier) SyncCollectionBooksCount(ctx context.Context, id int64) (gen.Collection, error) {
	col, ok := m.cols[id]
	if !ok {
		return gen.Collection{}, pgx.ErrNoRows
	}
	var cnt int32
	for _, cb := range m.cbs {
		if cb.CollectionID == id {
			cnt++
		}
	}
	col.BooksCount = cnt
	m.cols[id] = col
	return col, nil
}
func (m *memColQuerier) ListCollectionsByBookID(ctx context.Context, arg gen.ListCollectionsByBookIDParams) ([]gen.Collection, error) {
	return nil, nil
}
func (m *memColQuerier) ListCollectionBooks(ctx context.Context, arg gen.ListCollectionBooksParams) ([]gen.CollectionBook, error) {
	var out []gen.CollectionBook
	for _, cb := range m.cbs {
		if cb.CollectionID == arg.CollectionID {
			out = append(out, cb)
		}
	}
	return out, nil
}
func (m *memColQuerier) CountCollectionBooks(ctx context.Context, collectionID int64) (int64, error) {
	var cnt int64
	for _, cb := range m.cbs {
		if cb.CollectionID == collectionID {
			cnt++
		}
	}
	return cnt, nil
}
func (m *memColQuerier) GetCollectionBook(ctx context.Context, arg gen.GetCollectionBookParams) (gen.CollectionBook, error) {
	for _, cb := range m.cbs {
		if cb.CollectionID == arg.CollectionID && cb.BookID == arg.BookID {
			return cb, nil
		}
	}
	return gen.CollectionBook{}, pgx.ErrNoRows
}
func (m *memColQuerier) CreateCollectionBook(ctx context.Context, arg gen.CreateCollectionBookParams) (gen.CollectionBook, error) {
	id := m.nextCBID
	m.nextCBID++
	cb := gen.CollectionBook{ID: id, CollectionID: arg.CollectionID, BookID: arg.BookID}
	m.cbs[id] = cb
	return cb, nil
}
func (m *memColQuerier) DeleteCollectionBookByID(ctx context.Context, id int64) error {
	delete(m.cbs, id)
	return nil
}
func (m *memColQuerier) GetCollectionBookByID(ctx context.Context, id int64) (gen.CollectionBook, error) {
	return gen.CollectionBook{}, pgx.ErrNoRows
}
func (m *memColQuerier) UpdateCollectionBookVotesCount(ctx context.Context, arg gen.UpdateCollectionBookVotesCountParams) error {
	return nil
}

func TestCreateAndToggleBookAndDetail(t *testing.T) {
	q := newMemColQuerier()
	ur := fakeUserReader{users: map[int64]contracts.UserSummary{1: {ID: 1, Name: "Alice", Slug: "alice"}}}
	br := fakeBookReader{books: map[int64]contracts.BookSummary{10: {ID: 10, Slug: "clean-code", ProductKey: "clean-code", Name: "Clean Code"}}}

	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, ur, br)
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})

	col, err := svc.CreateCollection(ctx, service.CreateCollectionInput{Name: "Favorites"})
	require.NoError(t, err)
	require.Equal(t, "collection", col.Collection.CollectionType)

	// Non-owner cannot toggle
	otherCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})
	_, err = svc.ToggleBook(otherCtx, col.Collection.Slug, 10)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindForbidden, appErr.Kind)

	// Owner adds book
	toggled, err := svc.ToggleBook(ctx, col.Collection.Slug, 10)
	require.NoError(t, err)
	require.True(t, toggled.Added)
	require.Equal(t, int32(1), toggled.BooksCount)

	// Detail hydrates book
	detail, err := svc.CollectionDetail(context.Background(), col.Collection.Slug, "", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, detail.Items, 1)
	require.Equal(t, "Clean Code", detail.Items[0].Book.Name)

	// Owner removes book
	toggled2, err := svc.ToggleBook(ctx, col.Collection.Slug, 10)
	require.NoError(t, err)
	require.False(t, toggled2.Added)
	require.Equal(t, int32(0), toggled2.BooksCount)
}
