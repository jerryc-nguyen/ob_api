package backfill

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Job describes a runnable backfill operation and the environment variables it requires.
type Job struct {
	ID           string
	Date         string
	Description  string
	RequiredEnvs []string
	Idempotent   bool
	Run          func(ctx context.Context, src, dst *pgxpool.Pool, log *slog.Logger, opts Options) error
}

var registry = []Job{
	{
		ID:           "legacy-rails-cutover",
		Date:         "2026-12-21",
		Description:  "Full one-time migration from legacy Rails DB (users, books, collections, reviews, comments, votes, chat, photos, search_documents)",
		RequiredEnvs: []string{"SOURCE_DATABASE_URL", "TARGET_DATABASE_URL"},
		Idempotent:   false,
		Run: func(ctx context.Context, src, dst *pgxpool.Pool, log *slog.Logger, opts Options) error {
			return NewRunner(src, dst, log, opts).Run(ctx)
		},
	},
	{
		ID:           "2026-12-23-search-users",
		Date:         "2026-12-23",
		Description:  "Index existing users into search_documents (entity_type = 'user') for Navbar grouped search",
		RequiredEnvs: []string{"DATABASE_URL"},
		Idempotent:   true,
		Run: func(ctx context.Context, _ *pgxpool.Pool, dst *pgxpool.Pool, log *slog.Logger, opts Options) error {
			return BackfillSearchUsers(ctx, dst, log, opts)
		},
	},
	{
		ID:           "2026-12-23-search-books",
		Date:         "2026-12-23",
		Description:  "Re-index existing books into search_documents (entity_type = 'book') by title + author only (excluding description)",
		RequiredEnvs: []string{"DATABASE_URL"},
		Idempotent:   true,
		Run: func(ctx context.Context, _ *pgxpool.Pool, dst *pgxpool.Pool, log *slog.Logger, opts Options) error {
			return BackfillSearchBooks(ctx, dst, log, opts)
		},
	},
}

// ListJobs returns all registered backfill jobs in chronological order.
func ListJobs() []Job {
	out := make([]Job, len(registry))
	copy(out, registry)
	return out
}

// FindJob looks up a registered backfill job by its ID.
func FindJob(id string) (Job, bool) {
	for _, j := range registry {
		if j.ID == id {
			return j, true
		}
	}
	return Job{}, false
}
