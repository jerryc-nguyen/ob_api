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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE taggings, user_tags RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestTagsStore_DefaultSeedsAndDeduplication(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	defaults, err := q.ListDefaultTags(ctx)
	require.NoError(t, err)
	require.Len(t, defaults, 2)
	require.Equal(t, "da-doc", defaults[0].Slug)
	require.Equal(t, "yeu-thich", defaults[1].Slug)

	tag1, err := q.UpsertTag(ctx, gen.UpsertTagParams{
		Name:    "System design",
		Slug:    "system-design",
		TagType: "collection",
	})
	require.NoError(t, err)

	tag2, err := q.UpsertTag(ctx, gen.UpsertTagParams{
		Name:    "system design",
		Slug:    "system-design",
		TagType: "collection",
	})
	require.NoError(t, err)
	require.Equal(t, tag1.ID, tag2.ID)

	ut1, err := q.CreateUserTag(ctx, gen.CreateUserTagParams{
		UserID:     1,
		TagID:      tag1.ID,
		Visibility: "private",
	})
	require.NoError(t, err)

	ut2, err := q.CreateUserTag(ctx, gen.CreateUserTagParams{
		UserID:     2,
		TagID:      tag1.ID,
		Visibility: "public",
	})
	require.NoError(t, err)
	require.NotEqual(t, ut1.ID, ut2.ID)

	user1ID := int64(1)
	tg, err := q.CreateTagging(ctx, gen.CreateTaggingParams{
		TagID:        tag1.ID,
		UserTagID:    &ut1.ID,
		TaggableType: "book",
		TaggableID:   99,
		TaggerID:     &user1ID,
		Context:      "collection",
	})
	require.NoError(t, err)
	require.Positive(t, tg.ID)

	// Duplicate tagging violates unique constraint
	_, err = q.CreateTagging(ctx, gen.CreateTaggingParams{
		TagID:        tag1.ID,
		UserTagID:    &ut1.ID,
		TaggableType: "book",
		TaggableID:   99,
		TaggerID:     &user1ID,
		Context:      "collection",
	})
	require.True(t, db.IsUniqueViolation(err))

	tagIDs, err := q.ListTagIDsByTaggerAndItem(ctx, gen.ListTagIDsByTaggerAndItemParams{
		TaggerID:     &user1ID,
		TaggableType: "book",
		TaggableID:   99,
	})
	require.NoError(t, err)
	require.Equal(t, []int64{tag1.ID}, tagIDs)

	require.NoError(t, q.UpdateTaggingSortValue1(ctx, gen.UpdateTaggingSortValue1Params{
		ID:         tg.ID,
		SortValue1: 7,
	}))

	items, err := q.ListTaggingsByUserTag(ctx, gen.ListTaggingsByUserTagParams{
		UserTagID: &ut1.ID,
		Limit:     10,
		Offset:    0,
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, int32(7), items[0].SortValue1)
}
