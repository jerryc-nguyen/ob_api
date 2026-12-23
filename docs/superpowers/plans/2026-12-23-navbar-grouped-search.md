# Navbar Grouped Search (Books & Users) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable searching both books and users from the Navbar search input, returning `{ books, users }` from `GET /api/v1/search/autocomplete` and rendering them in a shadcn `Popover` + `Command` (`cmdk`) dropdown.

**Architecture:** `ob_api` indexes `user` entities into `search_documents` (`entity_type = "user"`) via River on user creation and via `backfillSearchDocuments`, and hydrates `UserSummary` via `contracts.UserReader` in `modules/search`. `ob_web` adds `popover.tsx` and `command.tsx` (`cmdk`) under `src/components/ui/`, updates `searchApi.autocomplete`, and updates `SearchBar.tsx` with `<Command shouldFilter={false}>`.

**Tech Stack:** Go (Gin, sqlc, River, pgx), Next.js 16, React 19, Tailwind CSS, shadcn (`radix-ui`, `cmdk`), Vitest + Testing Library.

**Spec:** `ob_api/docs/superpowers/specs/2026-12-23-navbar-grouped-search-design.md`

---

### Task 1: Index `user` into `search_documents` in `auth` and `backfill`

**Files:**
- Modify: `ob_api/internal/modules/auth/module.go`
- Modify: `ob_api/internal/modules/auth/service/service.go`
- Modify: `ob_api/internal/modules/auth/service/oauth_login.go`
- Modify: `ob_api/internal/modules/auth/service/dev_login.go`
- Modify: `ob_api/internal/app/api.go`
- Modify: `ob_api/internal/backfill/runner.go`
- Test: `ob_api/internal/modules/auth/service/service_test.go`

- [ ] Add `RiverClient *river.Client[pgx.Tx]` (optional/nil-safe for tests) to `auth.Deps` and `auth/service.Service` (or a small helper `enqueueUserSearchDoc(ctx, tx, user)`).
- [ ] In `oauth_login.go` and `dev_login.go`, when a new user is created via `CreateUser`, insert a `contracts.SearchDocUpsertArgs` job with `EntityType: "user"`, `EntityID: user.ID`, `Slug: user.Slug`, `Title: user.Name`, `Subtitle: user.Slug`, `SearchText: user.Name + " " + user.Slug`, `PopularityScore: user.AvailableBooksCount`.
- [ ] Update `auth.New` call in `ob_api/internal/app/api.go` to pass `RiverClient: riverClient`.
- [ ] Add `user` backfill block to `backfillSearchDocuments` in `ob_api/internal/backfill/runner.go`.
- [ ] Run `go test ./internal/modules/auth/...` to verify auth tests pass.

### Task 2: Update `modules/search` for `{ books, users }`

**Files:**
- Modify: `ob_api/internal/modules/search/service/service.go`
- Modify: `ob_api/internal/modules/search/service/autocomplete.go`
- Modify: `ob_api/internal/modules/search/handler/dto.go`
- Modify: `ob_api/internal/modules/search/handler/search_handler.go`
- Modify: `ob_api/internal/modules/search/module.go`
- Modify: `ob_api/internal/app/api.go`
- Test: `ob_api/internal/modules/search/service/service_test.go`
- Test: `ob_api/internal/modules/search/handler/search_handler_test.go`
- Test: `ob_api/internal/app/api_integration_test.go`

- [ ] Write/update failing tests in `service_test.go` and `search_handler_test.go` expecting `Autocomplete` to return `Books` and `Users` (and `SearchUserDTO` without `email`).
- [ ] Run tests to confirm failure.
- [ ] Update `search/service`: inject `contracts.UserReader`, query `"book"` (limit 5) and `"user"` (limit 5), add `hydrateUsers`.
- [ ] Update `search/handler`: add `SearchUserDTO`, update `AutocompleteDTO` to `{ Books, Users }`, update `Autocomplete`.
- [ ] Wire `UserReader: authMod.PublicReader()` in `search.Deps` and `api.go`.
- [ ] Update `api_integration_test.go` for `user` search document + `/api/v1/search/autocomplete`.
- [ ] Run `go test ./internal/modules/search/... ./internal/app/...` and verify pass.

### Task 3: Add shadcn `popover` and `command` components in `ob_web`

**Files:**
- Modify: `ob_web/package.json` (install `cmdk`)
- Create: `ob_web/src/components/ui/popover.tsx`
- Create: `ob_web/src/components/ui/command.tsx`

- [ ] Install `cmdk` in `ob_web`.
- [ ] Create `popover.tsx` using `radix-ui` (`Popover as PopoverPrimitive`).
- [ ] Create `command.tsx` using `cmdk` (`Command`, `CommandList`, `CommandEmpty`, `CommandGroup`, `CommandItem`, `CommandSeparator`).

### Task 4: Update `searchApi` and `SearchBar` with tests

**Files:**
- Modify: `ob_web/src/app/_domains/search/apis/index.ts`
- Modify: `ob_web/src/app/_domains/search/components/SearchBar.tsx`
- Create: `ob_web/src/app/_domains/search/components/__tests__/SearchBar.test.tsx`

- [ ] Add `SearchUserItem` and update `searchApi.autocomplete` return type in `apis/index.ts`.
- [ ] Write failing tests in `SearchBar.test.tsx` for grouped Books + Users rendering, empty state, and navigation on select.
- [ ] Run `npm test -- src/app/_domains/search/components/__tests__/SearchBar.test.tsx` to confirm failure.
- [ ] Update `SearchBar.tsx` using `Popover` + `PopoverAnchor` + `Command shouldFilter={false}` with `Sách` and `Người dùng` `CommandGroup`s, loading state, empty state, and `router.push` on select.
- [ ] Run `npm test` and `npm run typecheck` in `ob_web` to verify pass.
