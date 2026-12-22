//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/books/store/gen"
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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE user_books, book_attachments, books RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestBooksAndUserBooksStore(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	b, err := q.CreateBook(ctx, gen.CreateBookParams{
		Slug:          "clean-code-abc",
		ProductKey:    "clean-code-abc",
		Name:          "Clean Code",
		Author:        "Robert C. Martin",
		Description:   "<p>A handbook</p>",
		CoverImageUrl: "https://example.com/cc.jpg",
		OwnersCount:   1,
	})
	require.NoError(t, err)
	require.Positive(t, b.ID)

	ub, err := q.CreateUserBook(ctx, gen.CreateUserBookParams{
		UserID: 10,
		BookID: b.ID,
	})
	require.NoError(t, err)

	// Duplicate active user_book for same (user_id, book_id) violates partial unique index
	_, err = q.CreateUserBook(ctx, gen.CreateUserBookParams{
		UserID: 10,
		BookID: b.ID,
	})
	require.True(t, db.IsUniqueViolation(err))

	// Soft delete allows re-adding later
	_, err = q.SoftDeleteUserBook(ctx, ub.ID)
	require.NoError(t, err)

	_, err = q.CreateUserBook(ctx, gen.CreateUserBookParams{
		UserID: 10,
		BookID: b.ID,
	})
	require.NoError(t, err)
}
