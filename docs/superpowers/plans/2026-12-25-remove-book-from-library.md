# Remove Book from Personal Library & BookCard Action Menu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable an authenticated library owner on `/users/:slug?tab=library` to open a 3-dot action menu on `BookCard-4d9` (`Viết review`, `Lưu vào kệ sách`, `Xoá khỏi thư viện`), preview any affected shelves in a confirmation modal, and synchronously remove the book from both `user_books` and all of the user's shelves/collections.

**Architecture:** `ob_api` introduces a cross-module `contracts.ShelfBookRemover` interface implemented by `tags/public.go` and invoked by `books/library.Service.DeleteMyBook` before soft-deleting `user_books` and decrementing `books.owners_count`. `ob_web` adds an optional `actions` slot to `BookCard`, renders `LibraryBookActions` (Popover 3-dot menu) only when `tab === "library" && isOwner` in `ProfilePage`, reuses `GET /tags/me?book_id=...` inside `RemoveFromLibraryModal` to display affected shelves, and invalidates library/shelf/book caches upon deletion.

**Tech Stack:** Go 1.24, Gin, pgx/v5, sqlc, testify (`ob_api`); Next.js 16, React 19, TypeScript, TanStack Query, Tailwind CSS, Vitest, Testing Library (`ob_web`).

**Spec:** [2026-12-25-remove-book-from-library-design.md](../specs/2026-12-25-remove-book-from-library-design.md)

## Global Constraints

- Zero cross-module internal imports: `books/library` communicates with `tags` strictly via `internal/contracts.ShelfBookRemover` wired in `internal/app/api.go`.
- Synchronous removal only: no River background jobs for shelf cleanup (`DeleteMyBook` invokes `RemoveBookFromAllUserShelves` synchronously).
- Catalog ID vs `user_book_id` distinction: `DELETE /api/v1/my_books/:id` takes `book.id` (`user_book_id`), whereas `/reviews/new?book_id=...` and `GET /tags/me?book_id=...` take `catalogBookId = book.product_detail_id || book.id`.
- Traceable Debug IDs: all new `.tsx` components and interactive controls in `ob_web` must carry unique BEM + 3-hex `data-testid` attributes and pass `npm run check:testids`.
- Never commit `.env` or unrelated untracked files (`docs/ideas/`, `docs/templates/`, `pnpm-lock.yaml`, `pnpm-workspace.yaml`).

## Review Focus

- **Fail-safe deletion order:** If `ShelfBookRemover.RemoveBookFromAllUserShelves` fails, `DeleteMyBook` must return the error without soft-deleting `user_books` or decrementing `owners_count`, allowing safe retry.
- **Shelf cover image recalculation:** Removing the latest book from a shelf (`user_tags`) must recalculate `cover_image_url` to the next remaining book's cover (or `""` if the shelf becomes empty) and update `books_count` / `taggings_count`.
- **ID mismatch on `BookCard`:** Clicking `Viết review` or `Lưu vào kệ sách` from `ProfilePage` (`GET /users/:slug/books`) must use `book.product_detail_id || book.id` (catalog book ID), while `Xoá khỏi thư viện` must call `deleteMyBook(book.id)` (`user_book_id`).
- **Shelf preview fetch failure resilience:** If `GET /tags/me?book_id=...` fails inside `RemoveFromLibraryModal`, the modal must not stay permanently disabled — it should still allow the user to confirm deletion with a generic warning.
- **Owner-only visibility & link isolation:** The 3-dot button must NOT render when viewing another user's profile (`!isOwner`) or on `HomePage`/`FeedPage`, and clicking the 3-dot button must NOT trigger navigation to `/books/:slug`.

---

### Task 1 (`ob_api`): `contracts.ShelfBookRemover` & `tags/service` `RemoveBookFromAllUserShelves`

**Files:**
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/contracts/collections.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/store/queries/taggings.sql`
- Regenerate: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/store/gen/` (via `sqlc generate`)
- Create: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/service/remove_book_from_shelves.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/service/toggle_book.go` (extract shared user-tag cover/stats sync helper)
- Test: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/service/service_test.go`

**Interfaces:**
- Produces in `contracts`: `type ShelfBookRemover interface { RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error }`
- Produces in `tags/service`: `func (s *Service) RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error`

- [ ] **Step 1: Add `ShelfBookRemover` to `internal/contracts/collections.go` and `ListBookTaggingsByTagger` to `taggings.sql`, then run `sqlc generate`**

```sql
-- name: ListBookTaggingsByTagger :many
SELECT id, tag_id, user_tag_id
FROM taggings
WHERE tagger_id = $1
  AND taggable_type = 'book'
  AND taggable_id = $2;
```

Run: `go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate` (and ensure only `internal/modules/tags/store/gen/` changes are kept).

- [ ] **Step 2: Write the failing tests in `internal/modules/tags/service/service_test.go` (and implement `ListBookTaggingsByTagger` in `memTagQuerier`)**

Test cases:
- `TestService_RemoveBookFromAllUserShelves/removes_book_from_all_shelves_and_recalculates_stats_and_cover`: user has book `10` in 2 shelves (`yeu-thich` which also has book `11`, and `da-doc` which only has book `10`), plus another user Bob also has book `10` in `da-doc`. Calling `RemoveBookFromAllUserShelves(ctx, aliceID, 10)` deletes only Alice's taggings, updates `yeu-thich` `books_count = 1` and `cover_image_url` to book `11`'s cover, updates `da-doc` `books_count = 0` and `cover_image_url = ""`, decrements `tags.taggings_count`, and leaves Bob's tagging untouched.
- `TestService_RemoveBookFromAllUserShelves/noop_when_book_not_in_any_shelf`: returns `nil` without opening a transaction.

- [ ] **Step 3: Run test to verify it fails**

Run: `go test -v -run TestService_RemoveBookFromAllUserShelves ./internal/modules/tags/service/...`
Expected: FAIL (`RemoveBookFromAllUserShelves` undefined).

- [ ] **Step 4: Implement `RemoveBookFromAllUserShelves` and extract shared `syncUserTagAfterRemoval` helper**

Create `internal/modules/tags/service/remove_book_from_shelves.go` and share the cover-resolution + `SyncUserTagStats` + `SyncTagTaggingsCount` + `syncSearchDocument` helper with `toggle_book.go`.

- [ ] **Step 5: Run tests and commit**

Run: `go test -race -count=1 ./internal/modules/tags/...`
Expected: PASS

```bash
git add internal/contracts/collections.go internal/modules/tags/store/queries/taggings.sql internal/modules/tags/store/gen/ internal/modules/tags/service/
git commit -m "feat(tags): add RemoveBookFromAllUserShelves and contracts.ShelfBookRemover"
```

---

### Task 2 (`ob_api`): Expose `PublicShelfBookRemover` & Wire `books/library.DeleteMyBook`

**Files:**
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/public.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/tags/module.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/books/library/service.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/books/library/delete_my_book.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/books/module.go`
- Modify: `/Users/nhan/learning/ob_v2/ob_api/internal/app/api.go`
- Test: `/Users/nhan/learning/ob_v2/ob_api/internal/modules/books/library/service_test.go`

**Interfaces:**
- Consumes: `contracts.ShelfBookRemover` from Task 1.
- Produces: `tags.(*Module).PublicShelfBookRemover() contracts.ShelfBookRemover` and `books.(*Module).SetShelfBookRemover(contracts.ShelfBookRemover)`.

- [ ] **Step 1: Write failing tests in `internal/modules/books/library/service_test.go`**

Test cases:
- `TestDeleteMyBook_RemovesFromUserShelvesWithCatalogBookID`: user has `user_book` ID `1` pointing to catalog `book.ID = 191926`. Calling `DeleteMyBook(ctx, 1)` invokes `ShelfBookRemover.RemoveBookFromAllUserShelves(ctx, actor.UserID, 191926)` (catalog book ID, NOT `user_book_id`), soft-deletes `user_books`, and decrements `books.owners_count`.
- `TestDeleteMyBook_AbortsIfShelfRemovalFails`: when `ShelfBookRemover` returns an error, `DeleteMyBook` returns an error and leaves `user_books` active and `owners_count` unchanged.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -v -run TestDeleteMyBook ./internal/modules/books/library/...`
Expected: FAIL (`SetShelfBookRemover` undefined).

- [ ] **Step 3: Implement `PublicShelfBookRemover` in `tags`, `SetShelfBookRemover` in `books/library` & `books/module.go`, and wire in `internal/app/api.go`**

In `delete_my_book.go`: after ownership check (`row.UserID == actor.UserID`), if `s.shelfBookRemover != nil`, call `s.shelfBookRemover.RemoveBookFromAllUserShelves(ctx, actor.UserID, row.BookID)` before `s.txMgr.WithTx` soft-deletes `user_books` and decrements `owners_count`.

- [ ] **Step 4: Run full Go test suite & vet, then commit**

Run: `go test -race -count=1 ./... && go vet ./...`
Expected: PASS across all packages, 0 vet warnings.

```bash
git add internal/modules/tags/public.go internal/modules/tags/module.go internal/modules/books/library/ internal/modules/books/module.go internal/app/api.go
git commit -m "feat(books): remove book from all user shelves when deleting from library"
```

---

### Task 3 (`ob_web`): Add `actions` Slot to `BookCard` & Create `RemoveFromLibraryModal`

**Files:**
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/components/BookCard.tsx`
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/components/RemoveFromLibraryModal.tsx`
- Test: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/__tests__/RemoveFromLibraryModal.test.tsx`

**Interfaces:**
- Produces:
  - `BookCard({ book, variant = "grid", actions }: { book: BookItem; variant?: "grid" | "compact"; actions?: React.ReactNode })`
  - `RemoveFromLibraryModal({ book, open, onOpenChange }: { book: BookItem | null; open: boolean; onOpenChange: (open: boolean) => void })`

- [ ] **Step 1: Write failing tests in `src/app/_domains/books/__tests__/RemoveFromLibraryModal.test.tsx`**

Test cases:
- Fetches `shelvesApi.listMyShelves(catalogBookId)` (`product_detail_id || id`) when opened, displays names of shelves with `has_book: true` ("Đã đọc", "Yêu thích") in the warning box.
- Renders clean confirmation message without shelf warning when `has_book: true` list is empty.
- Still enables confirmation with generic fallback message if `shelvesApi.listMyShelves` rejects.
- Clicking confirm calls `booksApi.deleteMyBook(book.id)` (`user_book_id`), shows success toast, closes modal, and invalidates `["user-books"]`, `["my-shelves"]`, `["shelves"]`, `["shelf"]`, and `["book"]`.

- [ ] **Step 2: Run test to verify it fails**

Run: `npx vitest run src/app/_domains/books/__tests__/RemoveFromLibraryModal.test.tsx`
Expected: FAIL (module not found).

- [ ] **Step 3: Update `BookCard.tsx` (`actions` slot) and implement `RemoveFromLibraryModal.tsx`**

- In `BookCard.tsx`: wrap grid card in `<div data-testid="BookCard-4d9" className="group relative flex h-full flex-col">`, move `BookCard-4d9` from `<Link>` to the outer wrapper, render `{actions}` inside `<div className="absolute right-2 top-2 z-10">` when `actions` is provided.
- In `RemoveFromLibraryModal.tsx`: use `Dialog`, `DialogContent`, `DialogHeader`, `DialogTitle`, `DialogFooter`, `Button`, `shelvesApi.listMyShelves`, `booksApi.deleteMyBook`, and BEM + 3-hex `data-testid`s (`RemoveFromLibraryModal-a1c`, `RemoveFromLibraryModal__cancel-btn-b2d`, `RemoveFromLibraryModal__confirm-btn-c3e`).

- [ ] **Step 4: Run test to verify it passes and commit**

Run: `npx vitest run src/app/_domains/books/__tests__/RemoveFromLibraryModal.test.tsx`
Expected: PASS

```bash
git add src/app/_domains/books/components/BookCard.tsx src/app/_domains/books/components/RemoveFromLibraryModal.tsx src/app/_domains/books/__tests__/RemoveFromLibraryModal.test.tsx
git commit -m "feat(books): add BookCard actions slot and RemoveFromLibraryModal"
```

---

### Task 4 (`ob_web`): Create `LibraryBookActions` & Wire into `ProfilePage`

**Files:**
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/components/LibraryBookActions.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/index.ts` (export `LibraryBookActions`, `RemoveFromLibraryModal`)
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/ProfilePage/ProfilePage.tsx`
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/books/__tests__/LibraryBookActions.test.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/ProfilePage/__tests__/ProfilePage.test.tsx`

**Interfaces:**
- Produces: `LibraryBookActions({ book, onSaveToShelf, onRemove }: { book: BookItem; onSaveToShelf: (book: BookItem) => void; onRemove: (book: BookItem) => void })`

- [ ] **Step 1: Write failing tests in `LibraryBookActions.test.tsx` and `ProfilePage.test.tsx`**

Test cases:
- `LibraryBookActions.test.tsx`: clicking 3-dot trigger opens popover with `Viết review` (`/reviews/new?book_id=${catalogBookId}` using `product_detail_id || id`), `Lưu vào kệ sách` (invokes `onSaveToShelf(book)`), and `Xoá khỏi thư viện` (invokes `onRemove(book)`).
- `ProfilePage.test.tsx`: passes `actions` to `BookCard` when `isOwner` is true on `library` tab, and passes `undefined` when `!isOwner`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `npx vitest run src/app/_domains/books/__tests__/LibraryBookActions.test.tsx src/app/(frontend)/_components/ProfilePage/__tests__/ProfilePage.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement `LibraryBookActions.tsx`, export from `@domain/books`, and wire `ProfilePage.tsx`**

- `LibraryBookActions`: uses `Popover`, `PopoverTrigger`, `PopoverContent`, `MoreVertical`, `PenLine`, `Bookmark`, `Trash2`, with BEM + 3-hex `data-testid`s (`LibraryBookActions-d4f`, `LibraryBookActions__trigger-btn-e5a`, `LibraryBookActions__review-link-f6b`, `LibraryBookActions__save-btn-7a8`, `LibraryBookActions__remove-btn-8b9`).
- `ProfilePage.tsx`: manage `shelfBook: BookItem | null` and `removeBook: BookItem | null` states; pass `actions={isOwner ? <LibraryBookActions book={book} onSaveToShelf={setShelfBook} onRemove={setRemoveBook} /> : undefined}` to `<BookCard>`; render `<SaveBookModal>` (when `shelfBook !== null`) and `<RemoveFromLibraryModal>` (when `removeBook !== null`).

- [ ] **Step 4: Run full frontend checks & commit**

Run: `npm run typecheck && npm run check:testids && npm test`
Expected: 0 TypeScript errors, `check:testids OK` (0 duplicates), all Vitest suites PASS.

```bash
git add src/app/_domains/books/components/LibraryBookActions.tsx src/app/_domains/books/index.ts src/app/_domains/books/__tests__/LibraryBookActions.test.tsx src/app/(frontend)/_components/ProfilePage/ProfilePage.tsx src/app/(frontend)/_components/ProfilePage/__tests__/ProfilePage.test.tsx
git commit -m "feat(profile): add 3-dot library book menu with review, shelf, and remove actions"
```
