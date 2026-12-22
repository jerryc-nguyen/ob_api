//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/search/store/gen"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE search_documents RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestSearchDocumentsStore(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	_, err := q.UpsertSearchDocument(ctx, gen.UpsertSearchDocumentParams{
		EntityType:      "book",
		EntityID:        1,
		Slug:            "nha-gia-kim",
		Title:           "Nhà Giả Kim",
		Subtitle:        "Paulo Coelho",
		SearchText:      "nha gia kim paulo coelho",
		PopularityScore: 100,
		Metadata:        []byte(`{"id":1}`),
	})
	require.NoError(t, err)

	// Upsert idempotently updates existing doc
	doc, err := q.UpsertSearchDocument(ctx, gen.UpsertSearchDocumentParams{
		EntityType:      "book",
		EntityID:        1,
		Slug:            "nha-gia-kim",
		Title:           "Nhà Giả Kim (Bản mới)",
		Subtitle:        "Paulo Coelho",
		SearchText:      "nha gia kim ban moi paulo coelho",
		PopularityScore: 150,
		Metadata:        []byte(`{"id":1}`),
	})
	require.NoError(t, err)
	require.Equal(t, int32(150), doc.PopularityScore)

	rows, err := q.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
		EntityType: "book",
		Query:      "gia kim",
		Limit:      10,
		Offset:     0,
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)

	cnt, err := q.CountSearchDocumentsByType(ctx, gen.CountSearchDocumentsByTypeParams{
		EntityType: "book",
		Query:      "gia kim",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), cnt)

	require.NoError(t, q.DeleteSearchDocument(ctx, gen.DeleteSearchDocumentParams{
		EntityType: "book",
		EntityID:   1,
	}))
}
