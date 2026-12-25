# `books` Feature-Based Refactor & `books/bookmark` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Reorganize `internal/modules/books` into feature-based sub-packages (`catalog/`, `library/`, `bookmark/`) and add `POST /api/v1/books/bookmark` wired to `tags` via `contracts.ShelfToggler`, then update `ob_web` (`ShelfListView-9f6`) to call it.

**Architecture:** `books/store/` remains the shared persistence layer. `catalog/`, `library/`, and `bookmark/` each own their own `handler.go`, `dto.go`, and `service.go` (plus unit tests). `tags` implements `contracts.ShelfToggler` via `PublicShelfToggler` so `books/bookmark` never accesses `user_tags`/`taggings` directly.

**Tech Stack:** Go 1.23+, Gin, pgx/v5, sqlc (`ob_api`); Next.js 16, React 19, TypeScript, Vitest (`ob_web`).

**Spec:** `docs/superpowers/specs/2026-12-25-books-feature-refactor-and-bookmark-design.md`

---

### Task 1: Add `contracts.ShelfToggler` & `tags.PublicShelfToggler` (`ob_api`)

**Files:**
- Modify: `internal/contracts/books.go` (or `internal/contracts/tags.go`)
- Modify: `internal/modules/tags/public.go` and `internal/modules/tags/module.go`

- [ ] **Step 1:** Add `ShelfToggleResult` and `ShelfToggler` interface to `internal/contracts/`.
- [ ] **Step 2:** Implement `PublicShelfToggler` in `internal/modules/tags/public.go` wrapping `tags/service/toggle_book.go`, and expose `PublicShelfToggler()` on `tags.Module`.
- [ ] **Step 3:** Run `go test -race -count=1 ./internal/modules/tags/...` and commit.

---

### Task 2: Create `books/bookmark` Feature Package (`ob_api`)

**Files:**
- Create: `internal/modules/books/bookmark/dto.go`
- Create: `internal/modules/books/bookmark/service.go`
- Create: `internal/modules/books/bookmark/handler.go`
- Create: `internal/modules/books/bookmark/handler_test.go`

- [ ] **Step 1:** Write failing tests in `bookmark/handler_test.go` (`POST /api/v1/books/bookmark` requires auth, validates `book_id` & `shelf_slug`, returns `{ saved, books_count }`).
- [ ] **Step 2:** Implement `bookmark/dto.go`, `bookmark/service.go`, and `bookmark/handler.go`.
- [ ] **Step 3:** Run `go test -race -count=1 ./internal/modules/books/bookmark/...` and commit.

---

### Task 3: Split `books` into `catalog/` and `library/` Feature Packages (`ob_api`)

**Files:**
- Create: `internal/modules/books/catalog/` (`dto.go`, `service.go`, `handler.go`, `handler_test.go`)
- Create: `internal/modules/books/library/` (`dto.go`, `service.go`, `add_my_book.go`, `update_my_book.go`, `delete_my_book.go`, `list_user_books.go`, `slug.go`, `handler.go`, `service_test.go`)
- Modify: `internal/modules/books/module.go` and `internal/app/api.go` (wire `SetShelfToggler`)
- Remove: old `internal/modules/books/service/` and `internal/modules/books/handler/` once migrated

- [ ] **Step 1:** Move catalog logic (`ListBooks`, `GetBookDetail`, `BookDTO`, `BookDetailDTO`) into `books/catalog/`.
- [ ] **Step 2:** Move library logic (`AddMyBook`, `UpdateMyBook`, `DeleteMyBook`, `ListUserBooks`, `slug.go`, `MyBookHandler`) into `books/library/`.
- [ ] **Step 3:** Update `books/module.go` and `internal/app/api.go` to wire `catalog`, `library`, and `bookmark` (including `booksMod.SetShelfToggler(tagsMod.PublicShelfToggler())`).
- [ ] **Step 4:** Remove old `books/service/` and `books/handler/`, run `go test -race -count=1 ./... && go vet ./...`, and commit.

---

### Task 4: Update `ob_web` to Call `POST /api/v1/books/bookmark`

**Files:**
- Modify: `src/app/_domains/shelves/apis/index.ts` (or `shelvesApi.toggleBookOnShelf`)
- Modify: `src/app/_domains/shelves/components/__tests__/SaveBookModal.test.tsx` (if mocking/asserting endpoint)

- [ ] **Step 1:** Update `toggleBookOnShelf` in `src/app/_domains/shelves/apis/index.ts` to `POST /books/bookmark` with `{ book_id: bookId, shelf_slug: shelfSlug }`.
- [ ] **Step 2:** Run `npm run typecheck && npm test` in `ob_web` and commit.
