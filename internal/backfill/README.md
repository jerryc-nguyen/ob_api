# Backfill Jobs

`cmd/backfill` contains manual, one-off CLI jobs (not built into the runtime Docker image).  
List all available jobs at any time with:

```bash
go run ./cmd/backfill --list
```

## Registered Jobs (by Date)

| Date | Job ID | What it backfills | Required Env | When to run | Idempotent |
| --- | --- | --- | --- | --- | --- |
| 2026-12-21 | `legacy-rails-cutover` | Full migration from legacy Rails DB (`users`, `books`, `collections`, `reviews`, `comments`, `votes`, `chat`, `photos`, `search_documents`) | `SOURCE_DATABASE_URL`, `TARGET_DATABASE_URL` | Once during Rails → Go DB cutover (or local migration testing) | No |
| 2026-12-23 | `2026-12-23-search-users` | Indexes all existing `users` into `search_documents` (`entity_type = 'user'`) for Navbar grouped search | `DATABASE_URL` | Once per environment (Local / Staging / Production) after deploying Navbar user search | Yes |
| 2026-12-23 | `2026-12-23-search-books` | Re-indexes all existing `books` into `search_documents` (`entity_type = 'book'`) by title + author only (excluding description) | `DATABASE_URL` | Once per environment to drop description/content from book search index | Yes |

## Usage Examples

```bash
# Dry-run on current DATABASE_URL
go run ./cmd/backfill --job=2026-12-23-search-users --dry-run

# Execute user search backfill
go run ./cmd/backfill --job=2026-12-23-search-users
```

## Adding a New Backfill

1. Create `internal/backfill/YYYY_MM_DD_<topic>.go` with a focused, idempotent function.
2. Register the job in `internal/backfill/jobs.go` with its `ID`, `Date`, `Description`, and `RequiredEnvs`.
3. Add a row to the table above so everyone knows what it does and when to run it.
