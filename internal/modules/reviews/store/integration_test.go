//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/reviews/store/gen"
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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE article_drafts, votes, comments, reviews RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestReviewsCommentsVotesStore(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	r1, err := q.CreateReview(ctx, gen.CreateReviewParams{
		UserID:          1,
		BookID:          10,
		ProductKey:      "clean-code",
		Title:           "Great",
		Content:         "Must read",
		ContentHtml:     "Must read",
		VoteStar:        5,
		ConfirmedOrigin: true,
	})
	require.NoError(t, err)

	r2, err := q.CreateReview(ctx, gen.CreateReviewParams{
		UserID:          2,
		BookID:          10,
		ProductKey:      "clean-code",
		Content:         "Good",
		ContentHtml:     "Good",
		VoteStar:        3,
		ConfirmedOrigin: true,
	})
	require.NoError(t, err)

	stats, err := q.GetBookRatingStats(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, int32(2), stats.TotalCount)
	require.InDelta(t, 4.0, stats.AvgRating, 0.001)

	_, err = pool.Exec(ctx, "INSERT INTO comments (user_id, commentable_type, commentable_id, comment) VALUES (2, 'Post', $1, 'Agreed!')", r1.ID)
	require.NoError(t, err)
	require.NoError(t, q.SyncReviewCommentsCount(ctx, r1.ID))

	comments, err := q.ListCommentsByReviewIDs(ctx, []int64{r1.ID, r2.ID})
	require.NoError(t, err)
	require.Len(t, comments, 1)

	_, err = q.CreateVote(ctx, gen.CreateVoteParams{UserID: 1, TargetType: "review", TargetID: r1.ID})
	require.NoError(t, err)
	_, err = q.CreateVote(ctx, gen.CreateVoteParams{UserID: 1, TargetType: "review", TargetID: r1.ID})
	require.True(t, db.IsUniqueViolation(err))

	// Article drafts CRUD
	bookID := int64(10)
	d1, err := q.UpsertReviewDraft(ctx, gen.UpsertReviewDraftParams{
		UserID:      1,
		BookID:      &bookID,
		ReviewID:    &r1.ID,
		Title:       "Draft 1",
		Content:     "Draft body",
		ContentHtml: "<p>Draft body</p>",
		VoteStar:    4,
	})
	require.NoError(t, err)
	require.Equal(t, "review", d1.Kind)

	gotDraft, err := q.GetReviewDraftByUserAndBook(ctx, gen.GetReviewDraftByUserAndBookParams{
		UserID: 1,
		BookID: &bookID,
	})
	require.NoError(t, err)
	require.Equal(t, d1.ID, gotDraft.ID)

	deletedIDs, err := q.DeleteReviewDraftByUserAndBook(ctx, gen.DeleteReviewDraftByUserAndBookParams{
		UserID: 1,
		BookID: &bookID,
	})
	require.NoError(t, err)
	require.Equal(t, []int64{d1.ID}, deletedIDs)
}
