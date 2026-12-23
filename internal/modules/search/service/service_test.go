package service_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/service"
	"ob_v2/api/internal/modules/search/store/gen"
	"ob_v2/api/internal/platform/httpkit"
)

type stubSearchQuerier struct {
	docs []gen.SearchDocument
}

func (s stubSearchQuerier) UpsertSearchDocument(ctx context.Context, arg gen.UpsertSearchDocumentParams) (gen.SearchDocument, error) {
	return gen.SearchDocument{}, nil
}
func (s stubSearchQuerier) DeleteSearchDocument(ctx context.Context, arg gen.DeleteSearchDocumentParams) error {
	return nil
}
func (s stubSearchQuerier) CountSearchDocumentsByType(ctx context.Context, arg gen.CountSearchDocumentsByTypeParams) (int64, error) {
	var cnt int64
	for _, d := range s.docs {
		if d.EntityType == arg.EntityType {
			cnt++
		}
	}
	return cnt, nil
}
func (s stubSearchQuerier) SearchDocumentsByType(ctx context.Context, arg gen.SearchDocumentsByTypeParams) ([]gen.SearchDocument, error) {
	var out []gen.SearchDocument
	for _, d := range s.docs {
		if d.EntityType == arg.EntityType {
			out = append(out, d)
		}
	}
	return out, nil
}

type stubBookReader struct {
	books map[int64]contracts.BookSummary
}

func (s stubBookReader) GetBySlugOrID(ctx context.Context, slugOrID string) (contracts.BookSummary, error) {
	return contracts.BookSummary{}, nil
}
func (s stubBookReader) GetByProductKey(ctx context.Context, key string) (contracts.BookSummary, error) {
	return contracts.BookSummary{}, nil
}
func (s stubBookReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.BookSummary, error) {
	return s.books, nil
}

func TestNormalizeSearchText(t *testing.T) {
	require.Equal(t, "nha gia kim", service.NormalizeSearchText("  Nhà   Giả   Kim  "))
	require.Equal(t, "dac nhan tam", service.NormalizeSearchText("Đắc Nhân Tâm"))
	require.Equal(t, "", service.NormalizeSearchText("   "))
}

type stubUserReader struct {
	users map[int64]contracts.UserSummary
}

func (s stubUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	return contracts.UserSummary{}, nil
}
func (s stubUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	return s.users, nil
}
func (s stubUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	return contracts.UserSummary{}, nil
}

func TestSearchBooks_BlankQueryReturnsEmpty(t *testing.T) {
	svc := service.New(stubSearchQuerier{}, stubBookReader{}, stubUserReader{})
	items, meta, err := svc.SearchBooks(context.Background(), "   ", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Empty(t, items)
	require.Equal(t, int64(0), meta.TotalCount)
}

func TestSearchBooksAndAutocomplete_HydratesBooksAndUsers(t *testing.T) {
	q := stubSearchQuerier{
		docs: []gen.SearchDocument{
			{EntityType: "book", EntityID: 1, Slug: "nha-gia-kim", Title: "Nhà Giả Kim"},
			{EntityType: "user", EntityID: 10, Slug: "nguyen-nhan", Title: "Nguyễn Nhân", PopularityScore: 3},
		},
	}
	br := stubBookReader{
		books: map[int64]contracts.BookSummary{
			1: {ID: 1, Slug: "nha-gia-kim", ProductKey: "nha-gia-kim", Name: "Nhà Giả Kim"},
		},
	}
	ur := stubUserReader{
		users: map[int64]contracts.UserSummary{
			10: {ID: 10, Name: "Nguyễn Nhân", Slug: "nguyen-nhan", AvatarURL: "avatar.jpg", City: "HCM", AvailableBooksCount: 3},
		},
	}
	svc := service.New(q, br, ur)

	items, meta, err := svc.SearchBooks(context.Background(), "Nhà Giả Kim", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(1), meta.TotalCount)

	ac, err := svc.Autocomplete(context.Background(), "nguyen")
	require.NoError(t, err)
	require.Len(t, ac.Books, 1)
	require.Len(t, ac.Users, 1)
	require.Equal(t, "Nguyễn Nhân", ac.Users[0].Name)

	acAt, err := svc.Autocomplete(context.Background(), "@nguyen")
	require.NoError(t, err)
	require.Empty(t, acAt.Books)
	require.Len(t, acAt.Users, 1)
	require.Equal(t, "Nguyễn Nhân", acAt.Users[0].Name)

	acOnlyAt, err := svc.Autocomplete(context.Background(), "@")
	require.NoError(t, err)
	require.Empty(t, acOnlyAt.Books)
	require.Empty(t, acOnlyAt.Users)
}
