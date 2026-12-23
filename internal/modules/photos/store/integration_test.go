//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/photos"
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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE photos RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestPhotosReader_ListAndBatch(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)

	_, err := pool.Exec(ctx, `
		INSERT INTO photos (attachable_type, attachable_id, role, file_path, thumb_path, width, height, nth) VALUES
		('review', 10, 'photo', 'uploads/attachments/2/p2.jpg', 'uploads/attachments/2/thumb_p2.jpg', 800, 600, 2),
		('review', 10, 'cover', 'uploads/attachments/1/c1.jpg', 'uploads/attachments/1/thumb_c1.jpg', 600, 900, 0),
		('review', 20, 'photo', 'uploads/attachments/3/p3.jpg', 'uploads/attachments/3/thumb_p3.jpg', 500, 500, 1),
		('book',   10, 'photo', 'uploads/attachments/4/b1.jpg', 'uploads/attachments/4/thumb_b1.jpg', 400, 600, 0)
	`)
	require.NoError(t, err)

	mod := photos.New(photos.Deps{Pool: pool})
	reader := mod.PublicReader()

	single, err := reader.ListByAttachable(ctx, "review", 10)
	require.NoError(t, err)
	require.Len(t, single, 2)
	require.Equal(t, "cover", single[0].Role)
	require.Equal(t, int32(0), single[0].Nth)
	require.Equal(t, "photo", single[1].Role)
	require.Equal(t, int32(2), single[1].Nth)

	grouped, err := reader.ListByAttachableIDs(ctx, "review", []int64{10, 20, 999})
	require.NoError(t, err)
	require.Len(t, grouped[10], 2)
	require.Len(t, grouped[20], 1)
	require.Empty(t, grouped[999])

	emptyGrouped, err := reader.ListByAttachableIDs(ctx, "review", nil)
	require.NoError(t, err)
	require.Empty(t, emptyGrouped)
}
