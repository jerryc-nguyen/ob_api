package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/service"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type fakeTxMgr struct{}

func (f fakeTxMgr) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeUserReader struct {
	users map[string]contracts.UserSummary
}

func (f fakeUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}
	return contracts.UserSummary{}, apperr.NotFound("Không tìm thấy người dùng", nil)
}

func (f fakeUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	return map[int64]contracts.UserSummary{}, nil
}

func (f fakeUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	if u, ok := f.users[slug]; ok {
		return u, nil
	}
	return contracts.UserSummary{}, apperr.NotFound("Không tìm thấy người dùng", nil)
}

type memBooksQuerier struct {
	nextBookID int64
	nextUBID   int64
	books      map[int64]gen.Book
	userBooks  map[int64]gen.UserBook
}

func newMemBooksQuerier() *memBooksQuerier {
	return &memBooksQuerier{
		nextBookID: 1,
		nextUBID:   1,
		books:      make(map[int64]gen.Book),
		userBooks:  make(map[int64]gen.UserBook),
	}
}

func (m *memBooksQuerier) CountRecentBooks(ctx context.Context) (int64, error) {
	return int64(len(m.books)), nil
}
func (m *memBooksQuerier) ListRecentBooks(ctx context.Context, arg gen.ListRecentBooksParams) ([]gen.Book, error) {
	var out []gen.Book
	for _, b := range m.books {
		out = append(out, b)
	}
	return out, nil
}
func (m *memBooksQuerier) CountTrendingBooks(ctx context.Context) (int64, error) { return 0, nil }
func (m *memBooksQuerier) ListTrendingBooks(ctx context.Context, arg gen.ListTrendingBooksParams) ([]gen.Book, error) {
	return nil, nil
}
func (m *memBooksQuerier) CountPopularBooks(ctx context.Context) (int64, error) { return 0, nil }
func (m *memBooksQuerier) ListPopularBooks(ctx context.Context, arg gen.ListPopularBooksParams) ([]gen.Book, error) {
	return nil, nil
}
func (m *memBooksQuerier) GetBookBySlug(ctx context.Context, slug string) (gen.Book, error) {
	for _, b := range m.books {
		if b.Slug == slug {
			return b, nil
		}
	}
	return gen.Book{}, pgx.ErrNoRows
}
func (m *memBooksQuerier) GetBookByProductKey(ctx context.Context, key string) (gen.Book, error) {
	for _, b := range m.books {
		if b.ProductKey == key {
			return b, nil
		}
	}
	return gen.Book{}, pgx.ErrNoRows
}
func (m *memBooksQuerier) GetBookByID(ctx context.Context, id int64) (gen.Book, error) {
	b, ok := m.books[id]
	if !ok {
		return gen.Book{}, pgx.ErrNoRows
	}
	return b, nil
}
func (m *memBooksQuerier) GetBooksByIDs(ctx context.Context, ids []int64) ([]gen.Book, error) {
	var out []gen.Book
	for _, id := range ids {
		if b, ok := m.books[id]; ok {
			out = append(out, b)
		}
	}
	return out, nil
}
func (m *memBooksQuerier) CreateBook(ctx context.Context, arg gen.CreateBookParams) (gen.Book, error) {
	id := m.nextBookID
	m.nextBookID++
	b := gen.Book{
		ID:            id,
		Slug:          arg.Slug,
		ProductKey:    arg.ProductKey,
		Name:          arg.Name,
		Author:        arg.Author,
		Isbn13:        arg.Isbn13,
		Description:   arg.Description,
		CoverImageUrl: arg.CoverImageUrl,
		OwnersCount:   arg.OwnersCount,
		CreatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	m.books[id] = b
	return b, nil
}
func (m *memBooksQuerier) IncrementBookOwnersCount(ctx context.Context, arg gen.IncrementBookOwnersCountParams) (gen.Book, error) {
	b, ok := m.books[arg.ID]
	if !ok {
		return gen.Book{}, pgx.ErrNoRows
	}
	b.OwnersCount += arg.OwnersCount
	m.books[arg.ID] = b
	return b, nil
}
func (m *memBooksQuerier) DecrementBookOwnersCount(ctx context.Context, id int64) (gen.Book, error) {
	b, ok := m.books[id]
	if !ok {
		return gen.Book{}, pgx.ErrNoRows
	}
	if b.OwnersCount > 0 {
		b.OwnersCount--
	}
	m.books[id] = b
	return b, nil
}
func (m *memBooksQuerier) UpdateBookRating(ctx context.Context, arg gen.UpdateBookRatingParams) (gen.Book, error) {
	return gen.Book{}, nil
}
func (m *memBooksQuerier) ListActiveUserBooksByUserID(ctx context.Context, arg gen.ListActiveUserBooksByUserIDParams) ([]gen.ListActiveUserBooksByUserIDRow, error) {
	var out []gen.ListActiveUserBooksByUserIDRow
	for _, ub := range m.userBooks {
		if ub.UserID == arg.UserID && !ub.DeletedAt.Valid {
			b := m.books[ub.BookID]
			out = append(out, gen.ListActiveUserBooksByUserIDRow{
				UserBookID:         ub.ID,
				UserID:             ub.UserID,
				BookID:             ub.BookID,
				CustomName:         ub.CustomName,
				CustomAuthor:       ub.CustomAuthor,
				CustomDescription:  ub.CustomDescription,
				UserBookCreatedAt:  ub.CreatedAt,
				Slug:               b.Slug,
				ProductKey:         b.ProductKey,
				Name:               b.Name,
				Author:             b.Author,
				Description:        b.Description,
				OwnersCount:        b.OwnersCount,
			})
		}
	}
	return out, nil
}
func (m *memBooksQuerier) CountActiveUserBooksByUserID(ctx context.Context, userID int64) (int64, error) {
	var count int64
	for _, ub := range m.userBooks {
		if ub.UserID == userID && !ub.DeletedAt.Valid {
			count++
		}
	}
	return count, nil
}
func (m *memBooksQuerier) GetActiveUserBookByID(ctx context.Context, id int64) (gen.GetActiveUserBookByIDRow, error) {
	ub, ok := m.userBooks[id]
	if !ok || ub.DeletedAt.Valid {
		return gen.GetActiveUserBookByIDRow{}, pgx.ErrNoRows
	}
	b := m.books[ub.BookID]
	return gen.GetActiveUserBookByIDRow{
		UserBookID:        ub.ID,
		UserID:            ub.UserID,
		BookID:            ub.BookID,
		CustomName:        ub.CustomName,
		CustomAuthor:      ub.CustomAuthor,
		CustomDescription: ub.CustomDescription,
		UserBookCreatedAt: ub.CreatedAt,
		Slug:              b.Slug,
		ProductKey:        b.ProductKey,
		Name:              b.Name,
		Author:            b.Author,
		Description:       b.Description,
		OwnersCount:       b.OwnersCount,
	}, nil
}
func (m *memBooksQuerier) GetActiveUserBookByUserAndBook(ctx context.Context, arg gen.GetActiveUserBookByUserAndBookParams) (gen.GetActiveUserBookByUserAndBookRow, error) {
	for _, ub := range m.userBooks {
		if ub.UserID == arg.UserID && ub.BookID == arg.BookID && !ub.DeletedAt.Valid {
			b := m.books[ub.BookID]
			return gen.GetActiveUserBookByUserAndBookRow{
				UserBookID:        ub.ID,
				UserID:            ub.UserID,
				BookID:            ub.BookID,
				Slug:              b.Slug,
				ProductKey:        b.ProductKey,
				Name:              b.Name,
				Author:            b.Author,
				Description:       b.Description,
				OwnersCount:       b.OwnersCount,
				UserBookCreatedAt: ub.CreatedAt,
			}, nil
		}
	}
	return gen.GetActiveUserBookByUserAndBookRow{}, pgx.ErrNoRows
}
func (m *memBooksQuerier) CreateUserBook(ctx context.Context, arg gen.CreateUserBookParams) (gen.UserBook, error) {
	id := m.nextUBID
	m.nextUBID++
	ub := gen.UserBook{
		ID:                id,
		UserID:            arg.UserID,
		BookID:            arg.BookID,
		CustomName:        arg.CustomName,
		CustomAuthor:      arg.CustomAuthor,
		CustomDescription: arg.CustomDescription,
		CreatedAt:         pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	m.userBooks[id] = ub
	return ub, nil
}
func (m *memBooksQuerier) UpdateUserBookCustomFields(ctx context.Context, arg gen.UpdateUserBookCustomFieldsParams) (gen.UserBook, error) {
	ub, ok := m.userBooks[arg.ID]
	if !ok || ub.DeletedAt.Valid {
		return gen.UserBook{}, pgx.ErrNoRows
	}
	if arg.CustomName != nil {
		ub.CustomName = arg.CustomName
	}
	if arg.CustomAuthor != nil {
		ub.CustomAuthor = arg.CustomAuthor
	}
	if arg.CustomDescription != nil {
		ub.CustomDescription = arg.CustomDescription
	}
	m.userBooks[arg.ID] = ub
	return ub, nil
}
func (m *memBooksQuerier) SoftDeleteUserBook(ctx context.Context, id int64) (gen.UserBook, error) {
	ub, ok := m.userBooks[id]
	if !ok || ub.DeletedAt.Valid {
		return gen.UserBook{}, pgx.ErrNoRows
	}
	ub.DeletedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	m.userBooks[id] = ub
	return ub, nil
}

func TestAddMyBook_CatalogAndDuplicateAndNewBook(t *testing.T) {
	q := newMemBooksQuerier()
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, fakeUserReader{})

	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 7, Role: "owner"})

	// Create new book
	res, created, err := svc.AddMyBook(ctx, service.AddMyBookInput{Name: "Sapiens", Author: "Harari"})
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, int32(1), res.OwnersCount)

	// Duplicate product_key for same user returns created=false (200)
	res2, created2, err := svc.AddMyBook(ctx, service.AddMyBookInput{ProductKey: res.ProductKey})
	require.NoError(t, err)
	require.False(t, created2)
	require.Equal(t, res.ID, res2.ID)

	// Another user adding same product_key increments owners_count
	ctx2 := contracts.WithActor(context.Background(), contracts.Actor{UserID: 8, Role: "owner"})
	res3, created3, err := svc.AddMyBook(ctx2, service.AddMyBookInput{ProductKey: res.ProductKey})
	require.NoError(t, err)
	require.True(t, created3)
	require.Equal(t, int32(2), res3.OwnersCount)
}

func TestUpdateAndDeleteMyBook_OwnershipAndOwnersCount(t *testing.T) {
	q := newMemBooksQuerier()
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, fakeUserReader{})

	ownerCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 1, Role: "owner"})
	otherCtx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 2, Role: "owner"})

	created, _, err := svc.AddMyBook(ownerCtx, service.AddMyBookInput{Name: "DDD"})
	require.NoError(t, err)

	// Non-owner cannot update
	newName := "DDD Updated"
	_, err = svc.UpdateMyBook(otherCtx, created.ID, service.UpdateMyBookInput{Name: &newName})
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindForbidden, appErr.Kind)

	// Owner can update
	updated, err := svc.UpdateMyBook(ownerCtx, created.ID, service.UpdateMyBookInput{Name: &newName})
	require.NoError(t, err)
	require.Equal(t, "DDD Updated", updated.Name)

	// Non-owner cannot delete
	err = svc.DeleteMyBook(otherCtx, created.ID)
	appErr, ok = apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindForbidden, appErr.Kind)

	// Owner deletes -> owners_count decremented
	require.NoError(t, svc.DeleteMyBook(ownerCtx, created.ID))
	detail, err := svc.GetBookDetail(context.Background(), created.ProductKey)
	require.NoError(t, err)
	require.Equal(t, int32(0), detail.OwnersCount)
}

func TestListBooksAndUserBooks(t *testing.T) {
	q := newMemBooksQuerier()
	_, _ = q.CreateBook(context.Background(), gen.CreateBookParams{Slug: "b1", ProductKey: "b1", Name: "Book 1"})
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxMgr{}, fakeUserReader{
		users: map[string]contracts.UserSummary{
			"alice": {ID: 1, Name: "Alice", Slug: "alice"},
		},
	})

	items, meta, err := svc.ListBooks(context.Background(), "recent", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(1), meta.TotalCount)

	uRes, err := svc.ListUserBooks(context.Background(), "alice", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Equal(t, "Alice", uRes.User.Name)
	require.Empty(t, uRes.Items)
}
