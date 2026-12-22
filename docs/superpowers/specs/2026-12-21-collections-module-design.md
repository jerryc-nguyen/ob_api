# Design Spec: Batch 3 — `collections` Module

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (`ob_v2/api`)
> **Reference Source:** `/Users/nhan/learning/ob_v2/api_rails/app/modules/collections`

---

## 1. Scope & Goals

Batch 3 implements the `collections` bounded context (`GET /api/v1/collections`, `POST /api/v1/collections`, `GET /api/v1/collections/:slug`, `POST /api/v1/collections/:slug/toggle_book`) and wires `contracts.CollectionReader` into `books` so `GET /api/v1/books/:slug` returns real collections.

## 2. Database Schema (`migrations/00004_create_collections_tables.sql`)

- **`collections`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `owner_id BIGINT NOT NULL`, `name TEXT NOT NULL`, `slug TEXT NOT NULL UNIQUE`, `description TEXT NOT NULL DEFAULT ''`, `banner_url TEXT NOT NULL DEFAULT ''`, `collection_type TEXT NOT NULL DEFAULT 'collection' CHECK (collection_type IN ('collection', 'shelf', 'vote', 'obook_data'))`, `is_default BOOLEAN NOT NULL DEFAULT false`, `books_count INTEGER NOT NULL DEFAULT 0`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Indexes: `idx_collections_owner_created (owner_id, created_at DESC)`, `idx_collections_public_list (created_at DESC) WHERE is_default = false AND books_count > 0`.
- **`collection_books`**: `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`, `collection_id BIGINT NOT NULL REFERENCES collections(id) ON DELETE CASCADE`, `book_id BIGINT NOT NULL`, `votes_count INTEGER NOT NULL DEFAULT 0`, `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.
  - Unique constraint: `CONSTRAINT uq_collection_books_col_book UNIQUE (collection_id, book_id)`.
  - Indexes: `idx_collection_books_col_votes (collection_id, votes_count DESC, id DESC)`, `idx_collection_books_book_id (book_id)`.

## 3. Contracts & Cross-Module Integration

- **`internal/contracts/collections.go`**:
  - `CollectionSummary{ID, Name, Slug, BooksCount}`
  - `CollectionReader` (`ListByBookID(ctx context.Context, bookID int64, limit int32) ([]CollectionSummary, error)`)
- **`books` integration**: `books.Deps.CollectionReader` (optional/wired in `internal/app/api.go`) populates `collections` in `GET /api/v1/books/:slug`.
- **`collections` consumes**: `contracts.UserReader` (`GetBySlug`, `GetByIDs`) and `contracts.BookReader` (`GetBySlugOrID`, `GetByIDs`).

## 4. Endpoints & Behavior

- `GET /api/v1/collections`: supports `user_slug`, `page`, `per_page <= 50`. When `user_slug` is provided, looks up user via `UserReader.GetBySlug` and returns that user's collections (empty list if user not found). Otherwise returns `is_default = false AND books_count > 0`. Batch-hydrates `owner` via `UserReader.GetByIDs`.
- `POST /api/v1/collections` (`RequireAuth`): validates `name` (`min=2,max=100`), optional `description`, optional `collection_type` (`collection|shelf|vote`, default `collection`). Generates unique slug and returns `201`.
- `GET /api/v1/collections/:slug`: finds by numeric `id` or `slug` (+ `user_slug` filter if present). Paginates `collection_books` (`votes_count DESC, id DESC`), batch-hydrates books via `BookReader.GetByIDs`, returns `CollectionDTO` + `items` (with `product_collection_id` and `votes_count`) + `meta`.
- `POST /api/v1/collections/:slug/toggle_book` (`RequireAuth`): verifies collection exists (`404`) and `owner_id == actor.UserID` (`403`), verifies book exists via `BookReader.GetBySlugOrID` (`404`), toggles `collection_books` and updates `books_count` in `TxManager.WithTx`, returns `{ added, books_count }`.
