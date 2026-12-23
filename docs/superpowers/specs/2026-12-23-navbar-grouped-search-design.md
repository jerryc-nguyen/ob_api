# Navbar Grouped Search (Books & Users) Design

**Date:** 2026-12-23  
**Scope:** `ob_api` (Backend) + `ob_web` (Frontend)  
**Status:** Draft for Review

---

## 1. Goal & Scope

Upgrade the Navbar quick-search experience so users can search for both **Books** and **Users** from a single keyword input, with grouped autocomplete results in a shadcn UI dropdown.

- **In scope:**
  - Index `user` entities into `search_documents` (`entity_type = "user"`) in `ob_api`, including realtime River sync on user creation/profile update and backfill support.
  - Update `GET /api/v1/search/autocomplete` to return `{ books, users }` (replacing `collections`).
  - Add shadcn `popover` and `command` (`cmdk`) UI components in `ob_web`.
  - Update `SearchBar` in `ob_web` to display grouped **Sách** and **Người dùng** results with keyboard navigation, loading/empty states, and direct navigation to `/books/[slug]` and `/users/[slug]`.
- **Out of scope:**
  - Dedicated `/search?q=...` full results page with pagination.
  - Searching or returning user `email` (PII protection).

---

## 2. Backend Design (`ob_api`)

### 2.1 Indexing Users into `search_documents`

Users are indexed into `search_documents` using the existing `NormalizeSearchText` + `tsv` + `popularity_score` mechanism:

| Field | Value |
| --- | --- |
| `entity_type` | `"user"` |
| `entity_id` | `user.ID` |
| `slug` | `user.Slug` |
| `title` | `user.Name` |
| `subtitle` | `user.Slug` |
| `body` | `""` |
| `search_text` | `NormalizeSearchText(user.Name + " " + user.Slug)` |
| `popularity_score` | `user.AvailableBooksCount` |
| `metadata` | `{}` |

- **Realtime sync:** In `internal/modules/auth/service`, whenever a user is created (`oauth_login.go`, `dev_login.go`) or updated (profile update / book count change if applicable), enqueue `contracts.SearchDocUpsertArgs` via River with `EntityType: "user"`.
- **Backfill:** Update `backfillSearchDocuments` in `internal/backfill/runner.go` to also backfill `users` into `search_documents` (`entity_type = "user"`).

### 2.2 Search Service (`internal/modules/search`)

- **`internal/modules/search/service/service.go`:**
  - Add `userReader contracts.UserReader` dependency to `Service` and `New(...)`. (Note: `contracts.UserReader` with `GetByIDs` already exists in `internal/contracts/auth.go`.)
- **`internal/modules/search/service/autocomplete.go`:**
  - Replace `AutocompleteResult` fields with:
    ```go
    type AutocompleteResult struct {
        Books []contracts.BookSummary
        Users []contracts.UserSummary
    }
    ```
  - Query `SearchDocumentsByType` for `"book"` (limit `5`) and `"user"` (limit `5`).
  - Hydrate books via `s.hydrateBooks(ctx, bookDocs)` and users via `s.hydrateUsers(ctx, userDocs)` (calling `s.userReader.GetByIDs`).
  - If `NormalizeSearchText(rawQuery) == ""`, return empty slices `[]contracts.BookSummary{}` and `[]contracts.UserSummary{}`.

### 2.3 Handler & API Contract (`internal/modules/search/handler`)

- **`dto.go`:**
  - Add `SearchUserDTO`:
    ```go
    type SearchUserDTO struct {
        ID                  int64  `json:"id"`
        Name                string `json:"name"`
        Slug                string `json:"slug"`
        AvatarURL           string `json:"avatar_url"`
        City                string `json:"city"`
        AvailableBooksCount int32  `json:"available_books_count"`
    }
    ```
  - `AvatarURL` is resolved with `mediakit.ResolveURL(photoHost, u.AvatarURL)`.
  - `Email` is intentionally omitted from `SearchUserDTO`.
  - Update `AutocompleteDTO`:
    ```go
    type AutocompleteDTO struct {
        Books []SearchBookDTO `json:"books"`
        Users []SearchUserDTO `json:"users"`
    }
    ```
- **`search_handler.go`:**
  - `Autocomplete` returns `AutocompleteDTO` with `Books` and `Users`.

### 2.4 Backend Wiring & Tests

- Update `internal/modules/search/module.go` and `internal/app/api.go` (and `api_integration_test.go`) to pass `UserReader` into the search module.
- Update/add tests:
  - `internal/modules/search/service/service_test.go`: verify `Autocomplete` returns both `Books` and `Users` and handles empty query.
  - `internal/modules/search/handler/search_handler_test.go`: verify `{ books, users }` JSON response and absence of `email`.
  - `internal/app/api_integration_test.go`: verify `GET /api/v1/search/autocomplete?q=...` returns grouped `books` and `users`.

---

## 3. Frontend Design (`ob_web`)

### 3.1 shadcn UI Components

Add two components under `src/components/ui/`:
1. **`popover.tsx`**: Built on `radix-ui` (already installed in `package.json`), exporting `Popover`, `PopoverTrigger`, `PopoverContent`, `PopoverAnchor`.
2. **`command.tsx`**: Install `cmdk` and add shadcn `Command`, `CommandList`, `CommandEmpty`, `CommandGroup`, `CommandItem`, `CommandSeparator`.

### 3.2 Search API & Types (`src/app/_domains/search/apis/index.ts`)

- Define `SearchUserItem`:
  ```ts
  export interface SearchUserItem {
    id: number;
    name: string;
    slug: string;
    avatar_url: string;
    city: string;
    available_books_count: number;
  }
  ```
- Update `searchApi.autocomplete(q)` return type to:
  ```ts
  ApiResponse<{ books: BookItem[]; users: SearchUserItem[] }>
  ```

### 3.3 `SearchBar` Component (`src/app/_domains/search/components/SearchBar.tsx`)

- **Placeholder:** `"Tìm kiếm sách, tác giả, bạn đọc..."`
- **Structure:**
  - Wrap the Navbar search `<Input>` in `<Popover open={open} onOpenChange={setOpen}>` and `<PopoverAnchor asChild>`.
  - Render `<PopoverContent onOpenAutoFocus={(e) => e.preventDefault()} align="start" className="w-[340px] sm:w-[380px] p-0">` so typing in `<Input>` never loses focus.
  - Inside `PopoverContent`, render `<Command shouldFilter={false}>` so `cmdk` does not re-filter server-returned Vietnamese diacritic-insensitive matches on the client.
  - **States inside `<CommandList>`:**
    - **Loading:** Show a subtle loading indicator/skeleton while the debounced request (`250ms`) is in flight.
    - **Empty:** `<CommandEmpty>Không tìm thấy sách hoặc người dùng phù hợp</CommandEmpty>` when a non-empty query finishes with 0 books and 0 users.
    - **Books group (`books.length > 0`):** `<CommandGroup heading="Sách">` with cover thumbnail (or fallback icon), `book.name`, and `book.author`. Selecting navigates to `/books/${book.slug || book.product_key}` and closes the popover.
    - **Separator:** `<CommandSeparator />` rendered only when both `books.length > 0` and `users.length > 0`.
    - **Users group (`users.length > 0`):** `<CommandGroup heading="Người dùng">` with `<Avatar>`, `user.name`, and `@${user.slug}` (plus `user.city` if non-empty). Selecting navigates to `/users/${user.slug}` and closes the popover.
- **Keyboard & Blur Handling:**
  - Closing on `Escape` or outside click is handled by Radix `Popover`.
  - Use `router.push(...)` on `CommandItem` `onSelect` (and clear/close popover cleanly).

### 3.4 Frontend Tests

- Add `src/app/_domains/search/components/__tests__/SearchBar.test.tsx` (Vitest + Testing Library):
  - Mock `searchApi.autocomplete` and `next/navigation` `useRouter`.
  - Verify grouped rendering of **Sách** and **Người dùng**.
  - Verify empty state when both arrays are empty.
  - Verify selecting a book or user triggers navigation to `/books/...` or `/users/...`.
