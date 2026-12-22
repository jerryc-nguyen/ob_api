//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/db"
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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE collection_books, collections RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestCollectionsStore(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	col, err := q.CreateCollection(ctx, gen.CreateCollectionParams{
		OwnerID:        1,
		Name:           "Top Tech Books",
		Slug:           "top-tech-books-abc",
		CollectionType: "collection",
		IsDefault:      false,
	})
	require.NoError(t, err)

	cb, err := q.CreateCollectionBook(ctx, gen.CreateCollectionBookParams{
		CollectionID: col.ID,
		BookID:       99,
	})
	require.NoError(t, err)
	require.Positive(t, cb.ID)

	// Duplicate (collection_id, book_id) violates unique constraint
	_, err = q.CreateCollectionBook(ctx, gen.CreateCollectionBookParams{
		CollectionID: col.ID,
		BookID:       99,
	})
	require.True(t, db.IsUniqueViolation(err))

	synced, err := q.SyncCollectionBooksCount(ctx, col.ID)
	require.NoError(t, err)
	require.Equal(t, int32(1), synced.BooksCount)

	byBook, err := q.ListCollectionsByBookID(ctx, gen.ListCollectionsByBookIDParams{
		BookID: 99,
		Limit:  10,
	})
	require.NoError(t, err)
	require.Len(t, byBook, 1)
}
