//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/auth/store/gen"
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

	_, err = pool.Exec(context.Background(), "TRUNCATE TABLE oauth_accounts, users RESTART IDENTITY CASCADE")
	require.NoError(t, err)
	return pool
}

func TestUsersAndOAuthStore(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	q := gen.New(pool)

	u1, err := q.CreateUser(ctx, gen.CreateUserParams{
		Email:     "Reader@Example.com",
		Name:      "Reader One",
		Slug:      "reader-one-abc123",
		AvatarUrl: "https://example.com/a.png",
		Role:      "owner",
	})
	require.NoError(t, err)
	require.Positive(t, u1.ID)

	// Case-insensitive lookup
	foundByEmail, err := q.GetUserByLowerEmail(ctx, "reader@example.com")
	require.NoError(t, err)
	require.Equal(t, u1.ID, foundByEmail.ID)

	// Partial unique index allows multiple users with empty email
	u2, err := q.CreateUser(ctx, gen.CreateUserParams{
		Email: "",
		Name:  "No Email 1",
		Slug:  "no-email-1",
		Role:  "owner",
	})
	require.NoError(t, err)

	u3, err := q.CreateUser(ctx, gen.CreateUserParams{
		Email: "",
		Name:  "No Email 2",
		Slug:  "no-email-2",
		Role:  "owner",
	})
	require.NoError(t, err)

	// Batch lookup
	users, err := q.GetUsersByIDs(ctx, []int64{u1.ID, u2.ID, u3.ID})
	require.NoError(t, err)
	require.Len(t, users, 3)

	// OAuth account creation and uniqueness
	oa, err := q.CreateOAuthAccount(ctx, gen.CreateOAuthAccountParams{
		UserID:      u1.ID,
		Provider:    "google_oauth2",
		Uid:         "google-uid-1",
		Email:       "reader@example.com",
		OauthName:   "Reader One",
		OauthAvatar: "https://example.com/a.png",
	})
	require.NoError(t, err)
	require.Equal(t, u1.ID, oa.UserID)

	foundOA, err := q.GetOAuthAccountByProviderUID(ctx, gen.GetOAuthAccountByProviderUIDParams{
		Provider: "google_oauth2",
		Uid:      "google-uid-1",
	})
	require.NoError(t, err)
	require.Equal(t, oa.ID, foundOA.ID)

	_, err = q.CreateOAuthAccount(ctx, gen.CreateOAuthAccountParams{
		UserID:   u2.ID,
		Provider: "google_oauth2",
		Uid:      "google-uid-1",
	})
	require.True(t, db.IsUniqueViolation(err))
}
