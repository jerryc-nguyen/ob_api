package backfill_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/backfill"
)

func TestMappers(t *testing.T) {
	require.Equal(t, "owner", backfill.MapUserRole(0))
	require.Equal(t, "admin", backfill.MapUserRole(5))
	require.Equal(t, "owner", backfill.MapUserRole(999))

	require.Equal(t, "collection", backfill.MapCollectionType(0))
	require.Equal(t, "shelf", backfill.MapCollectionType(1))
	require.Equal(t, "vote", backfill.MapCollectionType(2))
	require.Equal(t, "obook_data", backfill.MapCollectionType(3))

	vt, ok := backfill.MapVotableType("ProductReview")
	require.True(t, ok)
	require.Equal(t, "review", vt)
	vt, ok = backfill.MapVotableType("ProductCollection")
	require.True(t, ok)
	require.Equal(t, "collection_book", vt)
	_, ok = backfill.MapVotableType("Unknown")
	require.False(t, ok)

	require.Equal(t, int32(0), backfill.ClampVoteStar(-3))
	require.Equal(t, int32(5), backfill.ClampVoteStar(10))
	require.Equal(t, int32(4), backfill.ClampVoteStar(4))

	require.Equal(t, "a@b.com", backfill.NormalizeEmail("  A@B.COM "))
	require.Equal(t, "", backfill.NormalizeEmail("   "))
}
