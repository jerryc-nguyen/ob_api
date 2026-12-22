# Design Spec: Batch 2 — `books` Module

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (`ob_v2/api`)
> **Reference Source:** `/Users/nhan/learning/ob_v2/api_rails/app/modules/books`

---

## 1. Scope & Goals

Batch 2 implements the `books` bounded context (catalog browsing, book detail, user's personal library, and personal book CRUD) using a clean normalized PostgreSQL schema while preserving 100% API contract parity for `web/`.

### Included
- Migration `00003_create_books_tables.sql` (`books`, `book_attachments`, `user_books`).
- `sqlc.yaml` entry for `internal/modules/books/store` and `.golangci.yml` `no-cross-module-books` `depguard` rule.
- `internal/contracts/auth.go` extended `UserSummary` + `internal/contracts/books.go` (`BookSummary`, `BookReader`).
- `internal/modules/books/` (`module.go`, `errors.go`, `public.go`, `handler/`, `service/`, `store/`).
- Endpoints:
  - `GET /api/v1/books` (`filter`: `trending` | `popular` | `recent`, `page`, `per_page`)
  - `GET /api/v1/books/:slug` (lookup by `slug`, fallback `product_key`, fallback numeric `id`)
  - `GET /api/v1/users/:slug/books` (lookup user via `contracts.UserReader`, paginated `user_books`)
  - `POST /api/v1/my_books` (`RequireAuth`)
  - `PATCH /api/v1/my_books/:id` (`RequireAuth`)
  - `DELETE /api/v1/my_books/:id` (`RequireAuth`)
- Unit and integration tests.

### Deferred to Later Batches
- Real `reviews_count` and `collections` in `GET /api/v1/books/:slug` (returns `0` and `[]` in Batch 2; wired in Batches 3 & 4).
- `RecalculateRatingWorker` (Batch 4) and `SearchDocUpsert` River job (Batch 5).

---

## 2. Database Schema (`00003_create_books_tables.sql`)

- **`books`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `slug TEXT NOT NULL UNIQUE`, `product_key TEXT NOT NULL UNIQUE`, `name TEXT NOT NULL`, `author TEXT NOT NULL DEFAULT ''`, `isbn13 BIGINT`, `description TEXT NOT NULL DEFAULT ''`, `cover_image_url TEXT NOT NULL DEFAULT ''`, `rating_average DOUBLE PRECISION NOT NULL DEFAULT 0`, `rating_count INTEGER NOT NULL DEFAULT 0`, `owners_count INTEGER NOT NULL DEFAULT 0`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Indexes: `idx_books_created_at`, `idx_books_rating_count`, `idx_books_trending` (`rating_count, rating_average`).
- **`book_attachments`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE CASCADE`, `file_url TEXT NOT NULL`, `nth INTEGER NOT NULL DEFAULT 0`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Index: `idx_book_attachments_book_nth (book_id, nth)`.
- **`user_books`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `user_id BIGINT NOT NULL`, `book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE CASCADE`, `custom_name TEXT`, `custom_author TEXT`, `custom_description TEXT`, `deleted_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Indexes: `idx_user_books_user_active (user_id, created_at DESC) WHERE deleted_at IS NULL`, `idx_user_books_active_unique UNIQUE (user_id, book_id) WHERE deleted_at IS NULL`.

---

## 3. Contracts & API Parity

- **`contracts.UserSummary`:** `ID`, `Name`, `Slug`, `AvatarURL`, `Email`, `About`, `City`, `Role`, `AvailableBooksCount`, `CreatedAt`.
- **`contracts.BookSummary` & `contracts.BookReader`:** `GetBySlugOrID(ctx, slugOrID)`, `GetByProductKey(ctx, key)`, `GetByIDs(ctx, ids)`.
- **`BookDTO`:** `id`, `slug`, `product_key`, `name`, `author`, `isbn13`, `description` (HTML sanitized via `sanitizer.CleanUGC`), `cover_image_url` (falls back to first `book_attachments.file_url` if `books.cover_image_url` is empty), `rating_average`, `rating_count`, `owner_id`, `product_detail_id`, `created_at`, `owners_count`, `obook_rating_average`, `obook_rating_count`.
- **`BookDetailDTO`:** embeds `BookDTO` + `reviews_count` + `collections` (`[]CollectionSummaryDTO`, non-null empty slice `[]`).
- **Personal library (`my_books`):**
  - `POST /api/v1/my_books`: with `product_key` -> finds catalog `books`; if active `user_books` exists returns `200` (`"Sách đã có trong thư viện"`); else inserts `user_books` + increments `books.owners_count` in `TxManager.WithTx` -> `201`. Without `product_key` -> requires `name` (`422`), creates `books` (`owners_count = 1`) + `user_books` in `TxManager.WithTx` -> `201`.
  - `PATCH /api/v1/my_books/:id`: verifies active `user_books` exists (`404`) and `user_id == actor.UserID` (`403`), updates `custom_name`/`custom_author`/`custom_description` -> `200`.
  - `DELETE /api/v1/my_books/:id`: verifies active `user_books` exists (`404`) and `user_id == actor.UserID` (`403`), soft-deletes `user_books` and decrements `books.owners_count` (floor `0`) in `TxManager.WithTx` -> `200`.
