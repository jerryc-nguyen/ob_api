package backfill

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJobRegistry(t *testing.T) {
	jobs := ListJobs()
	require.GreaterOrEqual(t, len(jobs), 2)

	legacy, ok := FindJob("legacy-rails-cutover")
	require.True(t, ok)
	require.Equal(t, []string{"SOURCE_DATABASE_URL", "TARGET_DATABASE_URL"}, legacy.RequiredEnvs)

	searchUsers, ok := FindJob("2026-12-23-search-users")
	require.True(t, ok)
	require.Equal(t, "2026-12-23", searchUsers.Date)
	require.Equal(t, []string{"DATABASE_URL"}, searchUsers.RequiredEnvs)

	searchBooks, ok := FindJob("2026-12-23-search-books")
	require.True(t, ok)
	require.Equal(t, "2026-12-23", searchBooks.Date)
	require.Equal(t, []string{"DATABASE_URL"}, searchBooks.RequiredEnvs)

	_, ok = FindJob("does-not-exist")
	require.False(t, ok)
}
