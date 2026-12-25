# Design Spec: Remove Book from Personal Library & BookCard Action Menu

**Date:** 2026-12-25  
**Scope:** `ob_api` (`internal/contracts`, `internal/modules/tags`, `internal/modules/books/library`, `internal/app`) & `ob_web` (`BookCard`, `ProfilePage`, `RemoveFromLibraryModal`)  
**Status:** Draft for Review

---

## 1. Goal

Allow an authenticated owner viewing their own **Thư viện cá nhân** tab (`/users/:slug?tab=library`) to access a 3-dot action menu on `BookCard-4d9` (`Viết review`, `Lưu vào kệ sách`, `Xoá khỏi thư viện`). When removing a book from their library, show a confirmation modal listing any shelves/collections that currently contain the book, and upon confirmation, atomically remove the book from `user_books`, decrement `books.owners_count`, and remove it from all of the user's shelves/collections synchronously.

---

## 2. Backend Design (`ob_api`)

### 2.1. Cross-Module Contract (`internal/contracts/collections.go`)
Add `ShelfBookRemover` alongside `ShelfToggler`:
```go
type ShelfBookRemover interface {
	RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error
}
```

### 2.2. `tags` Module Implementation
- **SQL Query (`internal/modules/tags/store/queries/taggings.sql`):**
  Add `ListBookTaggingsByTagger`:
  ```sql
  -- name: ListBookTaggingsByTagger :many
  SELECT id, tag_id, user_tag_id
  FROM taggings
  WHERE tagger_id = $1
    AND taggable_type = 'book'
    AND taggable_id = $2;
  ```
  Regenerate `internal/modules/tags/store/gen` with `sqlc`.
- **Service (`internal/modules/tags/service/remove_book_from_shelves.go`):**
  - `RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error`:
    1. Validate `userID > 0 && bookID > 0`.
    2. Query `ListBookTaggingsByTagger(ctx, userID, bookID)`. If empty → return `nil` immediately (fast-path, no transaction).
    3. Open `s.txMgr.WithTx`:
       - Delete each tagging via `DeleteTaggingByID`.
       - Deduplicate affected `user_tag_id` and `tag_id` sets.
       - For each affected `user_tag_id`: fetch `GetLatestBookIDByUserTag` + `bookReader.GetByIDs` to resolve the new `cover_image_url` (empty string if no remaining books), call `SyncUserTagStats(userTagID, coverURL, false)`, `SyncTagTaggingsCount(tagID)`, and `syncSearchDocument(ctx, tx, syncedTag, syncedUT)`.
  - Extract shared user-tag cover/stats synchronization helper in `tags/service/` so `toggle_book.go` and `remove_book_from_shelves.go` share identical logic without duplication.
- **Public Adapter & Module Wiring (`tags/public.go`, `tags/module.go`):**
  - Add `PublicShelfBookRemover` implementing `contracts.ShelfBookRemover`.
  - Expose `m.PublicShelfBookRemover()`.

### 2.3. `books/library` Deletion Flow (`internal/modules/books/library/delete_my_book.go`)
- Add `shelfBookRemover contracts.ShelfBookRemover` + `SetShelfBookRemover` to `library.Service`, wired in `books/module.go` (`SetShelfBookRemover`) and `internal/app/api.go`.
- Execution order in `DeleteMyBook(ctx, userBookID)`:
  1. Verify actor via `contracts.ActorFromContext(ctx)` (401 if missing).
  2. Fetch `row, err := s.queries.GetActiveUserBookByID(ctx, userBookID)` (404 if `ErrNoRows`).
  3. Verify `row.UserID == actor.UserID` (403 otherwise).
  4. If `s.shelfBookRemover != nil`: call `s.shelfBookRemover.RemoveBookFromAllUserShelves(ctx, actor.UserID, row.BookID)`. If it returns an error, abort before modifying `user_books` so the user can retry safely without orphaned state.
  5. Run `s.txMgr.WithTx`: `SoftDeleteUserBook(userBookID)` + `DecrementBookOwnersCount(row.BookID)`.

---

## 3. Frontend Design (`ob_web`)

### 3.1. `BookCard` Action Menu (`src/app/_domains/books/components/BookCard.tsx`)
- Add optional `actions?: React.ReactNode` prop to `BookCard` (used only for `variant === "grid"` when caller supplies it).
- Wrap the grid card in `<div data-testid="BookCard-4d9" className="group relative flex h-full flex-col">`, keeping `<Link href={href}>` for the cover, title, author, and rating, and rendering `{actions}` as a sibling inside the relative container (`absolute top-2 right-2 z-10`) so menu clicks never trigger `<Link>` navigation.

### 3.2. `LibraryBookActions` & `RemoveFromLibraryModal` (`src/app/_domains/books/components/`)
- **`LibraryBookActions`:**
  - Rendered by `ProfilePage.tsx` inside `<BookCard actions={...} />` **only when** `tab === "library" && isOwner`.
  - Uses `@components/ui/popover` (`Popover`, `PopoverTrigger`, `PopoverContent`) with a 3-dot vertical button (`MoreVertical`, `h-8 w-8 rounded-full bg-white/90 backdrop-blur-xs shadow-sm`, visible on mobile/touch or menu-open and `md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100` on desktop).
  - Menu items:
    1. **Viết review** → `<Link href={/reviews/new?book_id=${catalogBookId}}>` where `catalogBookId = book.product_detail_id || book.id`.
    2. **Lưu vào kệ sách** → opens `SaveBookModal` (`@domain/shelves`) with `bookId={catalogBookId}`.
    3. Divider + **Xoá khỏi thư viện** (`text-[#C94A4A]`) → opens `RemoveFromLibraryModal`.
- **`RemoveFromLibraryModal`:**
  - Uses `@components/ui/dialog` (`Dialog`, `DialogContent`, `DialogHeader`, `DialogTitle`, `DialogFooter`).
  - When open, fetches `shelvesApi.listMyShelves(catalogBookId)` (`queryKey: ["my-shelves", catalogBookId]`) and filters `shelves.filter((s) => s.has_book)`.
  - Loading state: shows subtle loading placeholder for shelf impact and disables the confirm button until loaded (if the shelf fetch fails, still allows user to confirm deletion with a generic warning).
  - Impact warning: if `affectedShelves.length > 0`, displays the list of shelf names and warns that removing the book from the library will also remove it from those shelves.
  - On confirm: calls `booksApi.deleteMyBook(book.id)` (`book.id` is `user_book_id`), shows `toast.success("Đã xoá sách khỏi thư viện")`, closes modal, and invalidates `["user-books"]`, `["my-shelves"]`, `["shelves"]`, `["shelf"]`, and `["book"]`.
- **Traceable Debug IDs:** All new components and interactive controls follow the BEM + 3-hex convention in `docs/dev-skills/traceable-debug-ids` and pass `npm run check:testids`.

---

## 4. Verification Plan (TDD)

- **Backend (`ob_api`):**
  - `tags/service`: unit tests for `RemoveBookFromAllUserShelves` (removes across multiple shelves, updates `books_count`, `cover_image_url`, `taggings_count`, and no-ops when not on any shelf).
  - `books/library`: unit tests for `DeleteMyBook` verifying `ShelfBookRemover` is called with `row.BookID` (catalog ID), `user_books` is untouched if `ShelfBookRemover` fails, and ownership check remains enforced.
  - Full suite: `go test -race -count=1 ./... && go vet ./...`.
- **Frontend (`ob_web`):**
  - `ProfilePage` / `LibraryBookActions`: 3-dot menu only appears for `isOwner` in library tab; `Viết review` links to `catalogBookId`.
  - `RemoveFromLibraryModal`: shows affected shelves (`has_book: true`), handles zero-shelf state, calls `deleteMyBook(userBookId)`, and invalidates queries.
  - Full suite: `npm run typecheck && npm run check:testids && npm test`.
