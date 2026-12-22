# Design Spec: Batch 4 — `reviews` Module & Async Rating/Vote Workers

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (`ob_v2/api`)
> **Reference Source:** `/Users/nhan/learning/ob_v2/api_rails/app/modules/reviews`

---

## 1. Scope & Goals

Batch 4 implements the `reviews` bounded context (feeds, book reviews, review CRUD, nested comments, polymorphic-compatible vote toggling) and introduces the first **River Transactional Async Workers** (`books/worker/recalculate_rating_worker.go` and `collections/worker/sync_book_votes_worker.go`) running in `cmd/worker`.

## 2. Database Schema (`migrations/00005_create_reviews_comments_votes.sql`)

- **`reviews`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `user_id BIGINT NOT NULL`, `book_id BIGINT NOT NULL`, `product_key TEXT NOT NULL`, `title TEXT NOT NULL DEFAULT ''`, `content TEXT NOT NULL`, `content_html TEXT NOT NULL DEFAULT ''`, `vote_star INTEGER NOT NULL DEFAULT 0 CHECK (vote_star BETWEEN 0 AND 5)`, `confirmed_origin BOOLEAN NOT NULL DEFAULT true`, `cached_votes_up INTEGER NOT NULL DEFAULT 0`, `comments_count INTEGER NOT NULL DEFAULT 0`, `deleted_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Indexes: `idx_reviews_active_created (created_at DESC) WHERE deleted_at IS NULL`, `idx_reviews_active_votes (cached_votes_up DESC, created_at DESC) WHERE deleted_at IS NULL`, `idx_reviews_book_active (book_id, created_at DESC) WHERE deleted_at IS NULL`, `idx_reviews_user_active (user_id, created_at DESC) WHERE deleted_at IS NULL`.
- **`comments`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `review_id BIGINT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE`, `user_id BIGINT NOT NULL`, `parent_id BIGINT`, `comment TEXT NOT NULL`, `cached_votes_up INTEGER NOT NULL DEFAULT 0`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Index: `idx_comments_review_created (review_id, created_at ASC)`.
- **`votes`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `user_id BIGINT NOT NULL`, `target_type TEXT NOT NULL CHECK (target_type IN ('review', 'comment', 'collection_book'))`, `target_id BIGINT NOT NULL`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Unique constraint: `CONSTRAINT uq_votes_user_target UNIQUE (user_id, target_type, target_id)`.

## 3. Contracts & River Events

- **`internal/contracts/reviews.go`**: `BookRatingStats{Count int32, Average float64}` + `ReviewStatsReader` (`GetBookRatingStats(ctx, bookID)`).
- **`internal/contracts/collections.go`**: add `ExistsCollectionBook(ctx, id int64) (bool, error)` to `CollectionReader`.
- **`internal/contracts/events.go`**:
  - `ReviewRatingChangedArgs{BookID int64}` (`Kind: "review.rating_changed"`).
  - `CollectionBookVoteChangedArgs{CollectionBookID int64, VotesCount int32}` (`Kind: "collection_book.vote_changed"`).
- **Workers (registered in `internal/app/worker.go`):**
  - `books/worker/RecalculateRatingWorker`: fetches `ReviewStatsReader.GetBookRatingStats(ctx, job.Args.BookID)` and updates `books.rating_count` & `books.rating_average` (idempotent).
  - `collections/worker/SyncBookVotesWorker`: updates `collection_books.votes_count` for `job.Args.CollectionBookID` (idempotent).

## 4. Endpoints & Anti-N+1

- `GET /api/v1/feeds` (`sort`: `latest` | `most_favorited`, `user_slug`, `page`, `per_page <= 50`).
- `GET /api/v1/books/:slug/reviews`.
- `POST /api/v1/reviews`, `PATCH /api/v1/reviews/:id`, `DELETE /api/v1/reviews/:id` (`RequireAuth`, enqueues `ReviewRatingChangedArgs` inside `TxManager.WithTx` using `river.InsertTx`).
- `POST /api/v1/comments`, `DELETE /api/v1/comments/:id` (`RequireAuth`, updates `reviews.comments_count` in `TxManager.WithTx`).
- `POST /api/v1/votes/toggle` (`RequireAuth`, maps `"Post"`/`"ProductReview"` -> `'review'`, `"Comment"` -> `'comment'`, `"ProductCollection"` -> `'collection_book'`; enqueues `CollectionBookVoteChangedArgs` inside `TxManager.WithTx` for `'collection_book'`).
- **Batch hydration:** `Feeds` & `BookReviews` batch-load comments for all reviews in page, batch-load all users (`UserReader.GetByIDs`), and batch-load all books (`BookReader.GetByIDs`).
