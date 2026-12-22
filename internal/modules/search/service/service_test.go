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

func TestSearchBooks_BlankQueryReturnsEmpty(t *testing.T) {
	svc := service.New(stubSearchQuerier{}, stubBookReader{})
	items, meta, err := svc.SearchBooks(context.Background(), "   ", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Empty(t, items)
	require.Equal(t, int64(0), meta.TotalCount)
}

func TestSearchBooksAndAutocomplete_HydratesBooks(t *testing.T) {
	q := stubSearchQuerier{
		docs: []gen.SearchDocument{
			{EntityType: "book", EntityID: 1, Slug: "nha-gia-kim", Title: "Nhà Giả Kim"},
			{EntityType: "collection", EntityID: 2, Slug: "top-sach", Title: "Top Sách", PopularityScore: 5},
		},
	}
	br := stubBookReader{
		books: map[int64]contracts.BookSummary{
			1: {ID: 1, Slug: "nha-gia-kim", ProductKey: "nha-gia-kim", Name: "Nhà Giả Kim"},
		},
	}
	svc := service.New(q, br)

	items, meta, err := svc.SearchBooks(context.Background(), "Nhà Giả Kim", httpkit.Pagination{Page: 1, PerPage: 20})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int64(1), meta.TotalCount)

	ac, err := svc.Autocomplete(context.Background(), "sách")
	require.NoError(t, err)
	require.Len(t, ac.Books, 1)
	require.Len(t, ac.Collections, 1)
}
