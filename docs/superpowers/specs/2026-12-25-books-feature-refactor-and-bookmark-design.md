# Design Spec: `books` Feature-Based Refactor & `books/bookmark`

**Date:** 2026-12-25
**Status:** Draft for Review
**Repositories:**
- Backend: `/Users/nhan/learning/ob_v2/ob_api` (Go / Gin / pgx / sqlc)
- Frontend: `/Users/nhan/learning/ob_v2/ob_web` (Next.js / React / TypeScript)

---

## 1. Overview & Goals

Reorganize `internal/modules/books` into feature-based sub-packages (adapting `backend-architecture.md` to Go) and introduce `books/bookmark` (`POST /api/v1/books/bookmark`) so saving a book to a shelf from `ShelfListView-9f6` is owned by the `books` domain while respecting module boundaries (`books` delegates shelf-tagging to `tags` via a `contracts` interface, never touching `user_tags`/`taggings` tables directly).

### Scope Boundaries
- **Included:**
  - Refactor `internal/modules/books` into `catalog/`, `library/`, and `bookmark/` feature packages, with `store/` as shared persistence and `module.go` + `public.go` at the module root.
  - Add `contracts.ShelfToggler` in `internal/contracts/` and implement it in `tags` (`PublicShelfToggler`).
  - Add `POST /api/v1/books/bookmark` in `books/bookmark` (`{ "book_id": int64, "shelf_slug": string }`).
  - Update `ob_web` (`shelvesApi` / `ShelfListView-9f6`) to call `POST /api/v1/books/bookmark`.
- **Excluded (YAGNI):**
  - Removing `POST /api/v1/tags/:slug/toggle` (kept for backwards compatibility).
  - Refactoring other modules (`tags`, `reviews`, `chat`) into feature sub-packages.

---

## 2. Backend Module Structure (`ob_api`)

```text
internal/modules/books/
├── module.go               # Wires catalog, library, bookmark, PublicReader, and routes
├── public.go               # PublicBookReader (contracts.BookReader)
├── errors.go
├── store/                  # Shared sqlc queries + gen/
├── catalog/                # Public book browsing & detail
│   ├── handler.go          #   GET /api/v1/books, GET /api/v1/books/:slug
│   ├── dto.go
│   └── service.go          #   ListBooks, GetBookDetail
├── library/                # Personal user library
│   ├── handler.go          #   GET /users/:slug/books, POST/PATCH/DELETE /my_books
│   ├── dto.go
│   ├── service.go
│   ├── add_my_book.go
│   ├── update_my_book.go
│   ├── delete_my_book.go
│   ├── list_user_books.go
│   └── slug.go
└── bookmark/               # Save/unsave book to user shelf
    ├── handler.go          #   POST /api/v1/books/bookmark
    ├── dto.go
    └── service.go          #   Calls contracts.ShelfToggler
```

### Cross-Module Contract (`internal/contracts`)
```go
type ShelfToggleResult struct {
    Saved      bool
    BooksCount int32
}

type ShelfToggler interface {
    ToggleBook(ctx context.Context, shelfSlug string, bookID int64) (ShelfToggleResult, error)
}
```
Implemented by `tags.PublicShelfToggler` (wrapping `tags/service/toggle_book.go`), injected into `booksMod.SetShelfToggler(...)` in `internal/app/api.go`.

### `POST /api/v1/books/bookmark` (Auth Required)
- Request: `{ "book_id": 191924, "shelf_slug": "tieu-thuyet-viet-nam" }`
- Response (`200 OK`): `{ "status": true, "message": "...", "data": { "saved": true, "books_count": 5 } }`

---

## 3. Frontend Update (`ob_web`)

- Update `shelvesApi.toggleBookOnShelf(shelfSlug, bookId)` (or `booksApi.bookmarkBook`) to call `POST /books/bookmark` with `{ book_id: bookId, shelf_slug: shelfSlug }`.
- Keep `ShelfListView-9f6` behavior and existing tests green.
