# `reviews` Module & Workers Implementation Plan

**Goal:** Implement the `reviews` module, `books/worker/recalculate_rating_worker.go`, `collections/worker/sync_book_votes_worker.go`, and wire `ReviewStatsReader` into `books`.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-reviews-module-design.md`

---

### Task 1: Migration, `sqlc.yaml`, `depguard`, & Contracts
- Create `migrations/00005_create_reviews_comments_votes.sql` and run `goose up` on `ob_v2_dev` & `ob_v2_test`.
- Add `reviews` to `sqlc.yaml` and `no-cross-module-reviews` to `.golangci.yml`.
- Create `internal/contracts/reviews.go`, update `internal/contracts/collections.go` & `collections/public.go`, and add River `JobArgs` to `internal/contracts/events.go`.

### Task 2: `reviews` Store (`sqlc` Queries + Integration Test) & Book/Collection Worker Queries
- Create `internal/modules/reviews/store/queries/{reviews,comments,votes}.sql`.
- Add `UpdateBookRating` to `books/store/queries/books.sql` and `UpdateCollectionBookVotesCount` + `ExistsCollectionBook` to `collections/store/queries/collection_books.sql`.
- Run `sqlc vet && sqlc generate` and test `reviews/store` against `ob_v2_test`.

### Task 3: `reviews` Service, `public.go`, & Workers (TDD)
- Implement `reviews/service/*` (with `JobInserter` interface so unit tests & `rivertest` work cleanly), `reviews/public.go`, `books/worker/recalculate_rating_worker.go`, and `collections/worker/sync_book_votes_worker.go`.
- Write unit tests for `reviews/service` and both workers.

### Task 4: `reviews` Handlers, `app/api.go`, `app/worker.go`, & Integration Tests (TDD)
- Implement `reviews/handler/*`, `reviews/module.go`, wire `ReviewStatsReader` into `books`, wire `reviews` into `app/api.go`, and wire workers into `app/worker.go`.
- Add `rivertest` transactional enqueueing + E2E integration tests in `internal/app/api_integration_test.go`.
- Run `go build ./... && go vet ./... && go test -race -count=1 ./... && go test -race -tags=integration -count=1 ./...` and commit cleanly.
