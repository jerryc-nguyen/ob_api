# Tag-Based Collections & Facebook-Style Bookmark UI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace per-user `collections` / `collection_books` with a shared `tags` + `user_tags` + `taggings` schema behind `/api/v1/tags`, and upgrade `ob_web` to `/shelf/:slug` with a Facebook Saved-style multi-select bookmark modal.

**Architecture:** `ob_api` normalizes tag names/slugs into a shared `tags` table (seeded with only 2 default shelves: `Đã đọc` and `Yêu thích`), lazily creates Many-to-Many `user_tags` rows per user (storing `visibility`, `cover_image_url`, `books_count`, `last_used_at`), and stores polymorphic links in `taggings` with generic `sort_value_1`/`sort_value_2`. `ob_web` moves detail URLs to `/shelf/[slug]` (redirecting `/collections/[slug]`) and replaces the `ShelfSelector` dropdown with a two-view `SaveBookModal` (`Thêm vào bộ sưu tập` and `Tạo bộ sưu tập`) using optimistic multi-select toggles.

**Tech Stack:** Go 1.23+, Gin, PostgreSQL 16+, goose, sqlc, pgx/v5, River; Next.js App Router, React, TypeScript, TanStack React Query, Tailwind CSS, Radix Dialog, Lucide icons, Sonner, Vitest + Testing Library.

**Spec:** `docs/superpowers/specs/2026-12-24-collections-tags-redesign-design.md`

## Global Constraints

- Only 2 default shared shelves exist in `tags`: `('Đã đọc', 'da-doc', 'shelf', true)` and `('Yêu thích', 'yeu-thich', 'shelf', true)`. New users start with `0` rows in `user_tags`.
- `tags` deduplicates by `UNIQUE (slug, tag_type)` with no random slug suffix; `user_tags` enforces `UNIQUE (user_id, tag_id)` with `visibility IN ('public', 'private')` defaulting to `'public'`; `taggings` uses `sort_value_1` and `sort_value_2` (no `votes_count` column) and preserves legacy `collection_books.id` values during migration.
- Backend API routes live under `/api/v1/tags`: `GET /tags`, `GET /tags/me`, `POST /tags`, `PATCH /tags/:slug`, `POST /tags/:slug/toggle`, `GET /tags/:slug`.
- Frontend browser URL is `/shelf/:slug` (with `/collections/:slug` redirecting to `/shelf/:slug` preserving query params); Vietnamese UI copy stays `"Bộ sưu tập"` / `"Kệ sách"`.
- Never run `git push` autonomously; commit each completed task cleanly.

## Review Focus

1. **Vietnamese `đ`/`Đ` & diacritic slug normalization:** `"  Sách   Đã Đọc!!  "` and `"Đã đọc"` must normalize cleanly to `"sach-da-doc"` and `"da-doc"` (never dropping `đ` to `"a-oc"`). Pinned in Task 2.
2. **Cover image recomputation on untag:** Removing the most recently saved book from a shelf must recompute `user_tags.cover_image_url` to the next most recent remaining book's cover (or `""` when empty), never leaving a stale URL. Pinned in Task 2.
3. **Private shelf isolation on shared slugs:** When User A has a `private` `"system-design"` shelf and User B has a `public` `"system-design"` shelf, `GET /api/v1/tags/system-design?user_slug=user-a` as User B or guest must return `404` (never leak User A's shelf or silently fall back to User B's). Pinned in Task 3.
4. **Legacy vote continuity via `sort_value_1`:** `ExistsCollectionBook(id)` and `SyncBookVotesWorker` must operate on `taggings.id` and `taggings.sort_value_1` so existing `votes` (`votable_type = 'collection_book'`) keep working without remapping. Pinned in Task 3.
5. **Rapid multi-toggle race in `SaveBookModal`:** Clicking the same shelf twice while a toggle mutation is in-flight must ignore the duplicate click for that slug and roll back optimistic state on error without closing the modal. Pinned in Task 6.

---

### Task 1: Database Migration (`tags`, `user_tags`, `taggings`) & `sqlc` Store Layer (`ob_api`)

**Files:**
- Create: `migrations/00014_replace_collections_with_tags.sql`
- Create: `internal/modules/collections/store/queries/tags.sql`
- Create: `internal/modules/collections/store/queries/user_tags.sql`
- Create: `internal/modules/collections/store/queries/taggings.sql`
- Delete: `internal/modules/collections/store/queries/collections.sql`
- Delete: `internal/modules/collections/store/queries/collection_books.sql`
- Regenerate: `internal/modules/collections/store/gen/*` (and other modules' `store/gen/models.go` via `make sqlc`)
- Test: `internal/modules/collections/store/integration_test.go`

**Interfaces:**
- Consumes: Existing `users` (`id`) and `books` (`id`, `cover_image_url`) tables from migrations `00002` and `00003`.
- Produces: `gen.Querier` methods for `tags`, `user_tags`, and `taggings`:
  - `ListDefaultTags(ctx) ([]gen.Tag, error)`
  - `UpsertTag(ctx, gen.UpsertTagParams) (gen.Tag, error)`
  - `GetTagBySlugAndType(ctx, gen.GetTagBySlugAndTypeParams) (gen.Tag, error)`
  - `GetDefaultTagBySlug(ctx, slug string) (gen.Tag, error)`
  - `SyncTagTaggingsCount(ctx, tagID int64) (gen.Tag, error)`
  - `UpsertUserTag(ctx, gen.UpsertUserTagParams) (gen.UserTag, error)`
  - `CreateUserTag(ctx, gen.CreateUserTagParams) (gen.UserTag, error)`
  - `GetUserTagByUserAndSlug(ctx, gen.GetUserTagByUserAndSlugParams) (gen.GetUserTagByUserAndSlugRow, error)`
  - `GetPublicUserTagBySlug(ctx, slug string) (gen.GetPublicUserTagBySlugRow, error)`
  - `ListUserTagsByUserID(ctx, gen.ListUserTagsByUserIDParams) ([]gen.ListUserTagsByUserIDRow, error)`
  - `ListUserTagsForModal(ctx, userID int64) ([]gen.ListUserTagsForModalRow, error)`
  - `CountUserTagsByUserID(ctx, gen.CountUserTagsByUserIDParams) (int64, error)`
  - `ListPublicUserTags(ctx, gen.ListPublicUserTagsParams) ([]gen.ListPublicUserTagsRow, error)`
  - `CountPublicUserTags(ctx) (int64, error)`
  - `UpdateUserTagMetadata(ctx, gen.UpdateUserTagMetadataParams) (gen.UserTag, error)`
  - `SyncUserTagStats(ctx, gen.SyncUserTagStatsParams) (gen.UserTag, error)`
  - `ListPublicUserTagsByBookID(ctx, gen.ListPublicUserTagsByBookIDParams) ([]gen.ListPublicUserTagsByBookIDRow, error)`
  - `GetTagging(ctx, gen.GetTaggingParams) (gen.Tagging, error)`
  - `GetTaggingByID(ctx, id int64) (gen.Tagging, error)`
  - `CreateTagging(ctx, gen.CreateTaggingParams) (gen.Tagging, error)`
  - `DeleteTaggingByID(ctx, id int64) error`
  - `ListTaggingsByUserTag(ctx, gen.ListTaggingsByUserTagParams) ([]gen.Tagging, error)`
  - `CountTaggingsByUserTag(ctx, userTagID *int64) (int64, error)`
  - `ListTagIDsByTaggerAndItem(ctx, gen.ListTagIDsByTaggerAndItemParams) ([]int64, error)`
  - `GetLatestBookIDByUserTag(ctx, userTagID *int64) (int64, error)`
  - `UpdateTaggingSortValue1(ctx, gen.UpdateTaggingSortValue1Params) error`

- [ ] **Step 1: Create migration `migrations/00014_replace_collections_with_tags.sql`**

Create `-- +goose Up` with:
1. `CREATE TABLE tags`, `CREATE TABLE user_tags`, `CREATE TABLE taggings` and all indexes/constraints exactly matching Section 2.1 of the spec.
2. Seed the 2 default shelves: `('Đã đọc', 'da-doc', 'shelf', true)` and `('Yêu thích', 'yeu-thich', 'shelf', true)` with `ON CONFLICT (slug, tag_type) DO NOTHING`.
3. Data migration from legacy `collections` & `collection_books`:
   - Deduplicate `collections` into `tags` by `(slug, collection_type)`.
   - Insert into `user_tags` for `collections` rows where `NOT (is_default = true AND books_count = 0)`.
   - Insert into `taggings` from `collection_books` using `OVERRIDING SYSTEM VALUE` preserving `id`, setting `sort_value_1 = cb.votes_count`, `taggable_type = 'book'`, `taggable_id = cb.book_id`, `tagger_id = c.owner_id`, `context = c.collection_type`.
   - Advance `taggings_id_seq` with `setval(pg_get_serial_sequence('taggings', 'id'), COALESCE((SELECT MAX(id) FROM taggings), 1), true)` and sync `tags.taggings_count`.
4. `DROP TABLE IF EXISTS collection_books; DROP TABLE IF EXISTS collections;`
5. `-- +goose Down` recreates `collections` and `collection_books` and drops `taggings`, `user_tags`, `tags`.

- [ ] **Step 2: Write `sqlc` query files and regenerate**

Create `internal/modules/collections/store/queries/tags.sql`, `user_tags.sql`, and `taggings.sql` implementing the exact `gen.Querier` methods listed in **Interfaces** above. Delete the legacy `collections.sql` and `collection_books.sql`.

Run: `make sqlc`
Expected: Exits 0 with no sqlc vet errors and regenerated `store/gen/*` files.

- [ ] **Step 3: Write store integration tests in `internal/modules/collections/store/integration_test.go`**

```go
func TestTagsStore_DefaultSeedsAndDeduplication(t *testing.T) {
    // 1. Verify ListDefaultTags returns exactly 2 rows: "da-doc" and "yeu-thich"
    // 2. Call UpsertTag twice with ("System design", "system-design", "collection") -> same tag.ID
    // 3. Create two user_tags for user1 (private) and user2 (public) sharing that tag.ID
    // 4. CreateTagging for user1 & book1, verify ListTagIDsByTaggerAndItem returns [tag.ID]
    // 5. UpdateTaggingSortValue1(tagging.ID, 7) -> ListTaggingsByUserTag orders highest sort_value_1 first
}
```

- [ ] **Step 4: Run store integration test (if DB available) or verify compilation**

Run: `go test -race -count=1 ./internal/modules/collections/store/...`
Expected: PASS (or integration build compiles cleanly with `go test -tags=integration -c ./internal/modules/collections/store`).

- [ ] **Step 5: Commit**

```bash
git add migrations/00014_replace_collections_with_tags.sql internal/modules/collections/store/ internal/modules/*/store/gen/
git commit -m "feat(db): replace collections tables with shared tags, user_tags, and taggings"
```

---

### Task 2: Slug Normalization & Core Tag Service (`ListMyShelves`, `CreateCollection`, `ToggleBook`, `UpdateCollection`) (`ob_api`)

**Files:**
- Modify: `internal/modules/collections/service/slug.go`
- Modify: `internal/modules/collections/service/service.go`
- Create: `internal/modules/collections/service/list_my_shelves.go`
- Modify: `internal/modules/collections/service/create_collection.go`
- Modify: `internal/modules/collections/service/toggle_book.go`
- Create: `internal/modules/collections/service/update_collection.go`
- Test: `internal/modules/collections/service/service_test.go`

**Interfaces:**
- Consumes: `gen.Querier` from Task 1, `contracts.BookReader`, `contracts.UserReader`, `contracts.ActorFromContext`.
- Produces:
  - `normalizeTagSlug(name string) string`
  - `type MyShelfItem struct { TagID int64; UserTagID *int64; Name, Slug, TagType, Visibility, CoverImageURL string; IsDefault, HasBook bool; BooksCount int32 }`
  - `type CreateCollectionInput struct { Name, Description, TagType, Visibility string; BookID *int64 }`
  - `type ToggleBookInput struct { Slug, TaggableType, TagType string; TaggableID int64 }`
  - `type ToggleBookResult struct { Added bool; BooksCount int32; CoverImageURL string; UserTagID int64 }`
  - `type UpdateCollectionInput struct { Slug string; Visibility *string; Description *string; BannerURL *string }`
  - `(*Service).ListMyShelves(ctx context.Context, bookID *int64) ([]MyShelfItem, error)`
  - `(*Service).CreateCollection(ctx context.Context, input CreateCollectionInput) (CollectionWithOwner, error)`
  - `(*Service).ToggleBook(ctx context.Context, input ToggleBookInput) (ToggleBookResult, error)`
  - `(*Service).UpdateCollection(ctx context.Context, input UpdateCollectionInput) (CollectionWithOwner, error)`

- [ ] **Step 1: Write failing unit tests in `internal/modules/collections/service/service_test.go`**

Include tests covering:
- `TestNormalizeTagSlug_VietnameseAndWhitespace`: asserts `"Đã đọc"` → `"da-doc"`, `"Yêu thích"` → `"yeu-thich"`, `"  Sách   Đã Đọc!!  "` → `"sach-da-doc"`, `"System design"` → `"system-design"`. *(Review Focus #1)*
- `TestListMyShelves_DefaultsFirstAndHasBook`: new user with 0 `user_tags` gets `[Đã đọc, Yêu thích]` with `UserTagID == nil`, `HasBook == false`; when `taggings` contains `da-doc`, `HasBook == true` and custom `user_tags` follow in `last_used_at DESC` order.
- `TestCreateCollection_SharedTagAndConflictAndAtomicBook`:
  - Rejects `"Đã đọc"` with `apperr.KindConflict`.
  - Rejects duplicate user_tag with `apperr.KindConflict`.
  - Succeeds with `BookID != nil`, creating `tags`, `user_tags` (`books_count=1`, `cover_image_url=book.CoverImageURL`), and `taggings` in one transaction.
- `TestToggleBook_LazyDefaultAndCoverImageRecompute`:
  - First toggle on `"da-doc"` lazily upserts `user_tags` and sets `cover_image_url` to book's cover.
  - Adding book2 updates `cover_image_url` to book2's cover; untoggling book2 recomputes `cover_image_url` back to book1's cover; untoggling book1 resets `cover_image_url` to `""`. *(Review Focus #2)*
- `TestUpdateCollection_PrivateRemovesFromSearch`: switching `visibility` to `"private"` enqueues/triggers search document removal (or skips search upsert).

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -race -count=1 ./internal/modules/collections/service/...`
Expected: FAIL (compile error / missing methods).

- [ ] **Step 3: Implement `slug.go`, `service.go`, `list_my_shelves.go`, `create_collection.go`, `toggle_book.go`, `update_collection.go`**

- `normalizeTagSlug`: map `đ`/`Đ` → `d` explicitly before NFD decomposition (`golang.org/x/text/unicode/norm` or rune table), strip combining marks (`unicode.Mn`), lowercase ASCII letters/digits, collapse non-alphanumeric runs to single `-`, trim `-`, fallback `"tag"`.
- `Service.enqueueSearchUpsert` only enqueues when `!tag.IsDefault && userTag.Visibility == "public" && userTag.BooksCount > 0` (using `EntityID: userTag.ID`).
- `ListMyShelves`: fetch `ListDefaultTags`, `ListUserTagsForModal(actor.UserID)`, and (if `bookID != nil`) `ListTagIDsByTaggerAndItem`; merge so defaults always appear first, followed by non-default `user_tags`.
- `CreateCollection`: default `TagType = "collection"`, `Visibility = "public"`; check default slug collision; in transaction upsert `tags`, insert `user_tags` (map Postgres `23505` unique violation to `apperr.Conflict`), optionally insert `taggings` + sync stats when `BookID != nil`.
- `ToggleBook`: default `TaggableType = "book"`; resolve `user_tag` or default `tag`; in transaction lazily `UpsertUserTag` if needed, toggle `taggings`, query `GetLatestBookIDByUserTag` + `bookReader.GetByIDs` on delete to recompute `cover_image_url`, call `SyncUserTagStats` and `SyncTagTaggingsCount`.
- `UpdateCollection`: validate `visibility` (`public`|`private`), call `UpdateUserTagMetadata`, sync search index.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -count=1 ./internal/modules/collections/service/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/collections/service/
git commit -m "feat(tags): implement shared tag slugify, my-shelves, atomic create, and lazy toggle"
```

---

### Task 3: Listing, Detail Privacy, Cross-Module Reader, Vote Worker & Backfill (`ob_api`)

**Files:**
- Modify: `internal/contracts/collections.go`
- Modify: `internal/modules/collections/service/list_collections.go`
- Modify: `internal/modules/collections/service/collection_detail.go`
- Modify: `internal/modules/collections/public.go`
- Modify: `internal/modules/collections/worker/sync_book_votes_worker.go`
- Modify: `internal/modules/collections/worker/sync_book_votes_worker_test.go`
- Modify: `internal/backfill/runner.go`
- Test: `internal/modules/collections/service/service_test.go`

**Interfaces:**
- Consumes: `gen.Querier` from Task 1, `CollectionWithOwner` from Task 2.
- Produces:
  - `contracts.CollectionSummary` extended with `OwnerSlug string`
  - `(*Service).ListCollections(ctx context.Context, userSlug, tagType string, p httpkit.Pagination) ([]CollectionWithOwner, httpkit.PaginationMeta, error)`
  - `(*Service).CollectionDetail(ctx context.Context, slug, userSlug string, p httpkit.Pagination) (CollectionDetailResult, error)`
  - `(*PublicCollectionReader).ListByBookID` and `ExistsCollectionBook` backed by `taggings` / `user_tags`
  - `(*SyncBookVotesWorker).Work` updating `taggings.sort_value_1`

- [ ] **Step 1: Write failing tests for privacy boundaries, `PublicCollectionReader`, and `SyncBookVotesWorker`**

Add tests in `internal/modules/collections/service/service_test.go` and `internal/modules/collections/worker/sync_book_votes_worker_test.go`:
- `TestListCollections_OwnerSeesPrivateGuestSeesOnlyPublic`: owner requesting `?user_slug=<self>` receives `public` + `private`; guest or another user receives only `public`.
- `TestCollectionDetail_PrivateShelfReturns404ForOtherUser`: User A has `private` `"system-design"`, User B has `public` `"system-design"`. Calling `CollectionDetail(ctxAsUserB, "system-design", "user-a", p)` returns `apperr.KindNotFound` (does NOT fall back to User B). *(Review Focus #3)*
- `TestCollectionDetail_MapsSortValue1ToVotesCount`: `taggings.SortValue1` is mapped to `CollectionBookItem.VotesCount`.
- `TestSyncBookVotesWorker_UpdatesSortValue1`: worker calls `UpdateTaggingSortValue1(ctx, {ID: CollectionBookID, SortValue1: VotesCount})`. *(Review Focus #4)*

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -race -count=1 ./internal/modules/collections/...`
Expected: FAIL.

- [ ] **Step 3: Implement updates across `contracts`, `list_collections.go`, `collection_detail.go`, `public.go`, `sync_book_votes_worker.go`, and `backfill/runner.go`**

- `contracts.CollectionSummary`: add `OwnerSlug string`.
- `list_collections.go`: check `actor, ok := contracts.ActorFromContext(ctx)`; pass `IncludePrivate: ok && actor.UserID == targetUser.ID` to `ListUserTagsByUserID` / `CountUserTagsByUserID`.
- `collection_detail.go`:
  - If `userSlug != ""`: resolve target user, call `GetUserTagByUserAndSlug`; if `visibility == "private"` and `(!ok || actor.UserID != row.UserID)` return `apperr.NotFound`.
  - If `userSlug == ""`: try actor's `GetUserTagByUserAndSlug` first if authenticated, otherwise `GetPublicUserTagBySlug`.
  - List books via `ListTaggingsByUserTag`, mapping `tagging.ID → ProductCollectionID` and `tagging.SortValue1 → VotesCount`.
- `public.go`: `ListByBookID` calls `ListPublicUserTagsByBookID` and enriches `OwnerSlug` via `userReader.GetByIDs`; `ExistsCollectionBook` calls `GetTaggingByID`.
- `sync_book_votes_worker.go`: call `UpdateTaggingSortValue1`.
- `internal/backfill/runner.go`: update table list and `migrateCollectionBooks` / `migrateCollections` to target `tags`, `user_tags`, `taggings` so the whole repo compiles cleanly.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -count=1 ./internal/modules/collections/... ./internal/backfill/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/contracts/collections.go internal/modules/collections/ internal/backfill/
git commit -m "feat(tags): enforce privacy in list/detail, wire taggings reader and vote sort_value_1"
```

---

### Task 4: HTTP Handlers & `/api/v1/tags` Routes (`ob_api`)

**Files:**
- Modify: `internal/modules/collections/handler/dto.go`
- Modify: `internal/modules/collections/handler/collection_handler.go`
- Modify: `internal/modules/collections/handler/routes.go`
- Modify: `internal/modules/books/handler/dto.go`
- Modify: `internal/modules/books/handler/book_handler.go`
- Modify: `internal/modules/collections/module.go` (if `PublicCollectionReader` needs `userReader`)
- Test: `internal/modules/collections/handler/collection_handler_test.go`

**Interfaces:**
- Consumes: `service.Service` methods from Tasks 2–3, `middleware.OptionalAuth` & `middleware.RequireAuth`.
- Produces: REST endpoints under `/api/v1/tags`:
  - `GET /api/v1/tags` (`OptionalAuth`)
  - `GET /api/v1/tags/me?book_id={id}` (`RequireAuth`)
  - `POST /api/v1/tags` (`RequireAuth`)
  - `PATCH /api/v1/tags/:slug` (`RequireAuth`)
  - `POST /api/v1/tags/:slug/toggle` (`RequireAuth`)
  - `GET /api/v1/tags/:slug?user_slug={u}` (`OptionalAuth`)
  - `books` `CollectionSummaryDTO` includes `owner_slug` (`json:"owner_slug"`).

- [ ] **Step 1: Write failing handler tests in `internal/modules/collections/handler/collection_handler_test.go`**

Test all `/api/v1/tags` endpoints:
- `GET /api/v1/tags/me?book_id=42` requires auth (`401` without token; `200` with token returning `MyShelfDTO[]` with resolved `cover_image_url`).
- `POST /api/v1/tags` accepts `{ name, visibility, book_id }` and returns `201` with `CollectionDTO` including `visibility` and `cover_image_url`.
- `POST /api/v1/tags/:slug/toggle` accepts `{ taggable_type, taggable_id }` (and defaults `taggable_type` to `"book"`) and returns `{ added, books_count, cover_image_url, user_tag_id }`.
- `PATCH /api/v1/tags/:slug` updates `visibility` / `description` / `banner_url`.
- `GET /api/v1/tags/:slug` passes optional auth context so owner can view `private` shelf.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -race -count=1 ./internal/modules/collections/handler/...`
Expected: FAIL.

- [ ] **Step 3: Implement DTOs, handler methods, `/api/v1/tags` routes, and `owner_slug` in books handler**

- Register `/tags` group in `handler/routes.go` (register `GET /me` before `GET /:slug` so Gin doesn't match `"me"` as `:slug`). Attach `middleware.OptionalAuth(verifier)` on `GET ""` and `GET "/:slug"`.
- Resolve `cover_image_url` and `banner_url` via `mediakit.ResolveURL(h.photoHost, ...)` in DTO converters.
- Add `OwnerSlug string \`json:"owner_slug"\`` to `books/handler/dto.go` `CollectionSummaryDTO` and populate it in `books/handler/book_handler.go`.

- [ ] **Step 4: Run full `ob_api` test suite**

Run: `go test -race -count=1 ./...`
Expected: PASS across all packages.

- [ ] **Step 5: Commit**

```bash
git add internal/modules/collections/ internal/modules/books/
git commit -m "feat(api): expose /api/v1/tags endpoints and owner_slug on book collection summaries"
```

---

### Task 5: Frontend API Client, Hooks, `/shelf/[slug]` Route & Privacy Badges (`ob_web`)

**Files:**
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/types/index.ts`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/apis/index.ts`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/hooks/useCollections.ts`
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/shelf/[slug]/page.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/collections/[slug]/page.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/CollectionCard.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/HomePage/HomePage.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/FeedPage/FeedPage.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/BookDetailPage/BookDetailPage.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/(frontend)/_components/CollectionDetailPage/CollectionDetailPage.tsx`
- Test: Update `HomePage.test.tsx`, `FeedPage.test.tsx`, `CollectionDetailPage.test.tsx`, `ProfilePage.test.tsx`

**Interfaces:**
- Consumes: `/api/v1/tags` endpoints from Task 4.
- Produces:
  - `MyShelfItem` (`tag_id`, `user_tag_id`, `name`, `slug`, `tag_type`, `is_default`, `visibility`, `books_count`, `cover_image_url`, `has_book`)
  - `CollectionItem` (adds `visibility: "public" | "private"`, `cover_image_url: string | null`)
  - `collectionsApi.listMyShelves(bookId: number)`, `collectionsApi.createCollection(payload: { name; description?; tag_type?; visibility?; book_id? })`, `collectionsApi.toggleBookInCollection(slug: string, bookId: number)`, `collectionsApi.updateCollection(slug: string, payload)`
  - `useMyShelves(bookId: number, enabled?: boolean)`
  - Route `/shelf/[slug]` + redirect from `/collections/[slug]`

- [ ] **Step 1: Update existing frontend tests to assert `/shelf/:slug` links and `Chỉ mình tôi` badge on private `CollectionCard`**

Update assertions in `CollectionDetailPage.test.tsx`, `HomePage.test.tsx`, `FeedPage.test.tsx`, and add a private-card assertion in `ProfilePage.test.tsx`.

- [ ] **Step 2: Run Vitest to verify tests fail before implementation**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && pnpm test -- --run src/app/\(frontend\)/_components/CollectionDetailPage src/app/\(frontend\)/_components/ProfilePage`
Expected: FAIL.

- [ ] **Step 3: Implement API client, types, hooks, `/shelf/[slug]` route, redirect, and link/card updates**

- `apis/index.ts`: switch all paths to `/tags`, `/tags/me`, `/tags/${slug}`, `/tags/${slug}/toggle`; send `{ taggable_type: "book", taggable_id: bookId }` on toggle.
- `hooks/useCollections.ts`: add `useMyShelves(bookId, enabled = true)` with query key `["my-shelves", bookId]`.
- `shelf/[slug]/page.tsx`: render `<CollectionDetailPage slug={slug} />`.
- `collections/[slug]/page.tsx`: read `params` + `searchParams` and call Next.js `redirect(\`/shelf/\${slug}...\`)` preserving `user` and `page`.
- `CollectionCard.tsx`: link to `/shelf/${collection.slug}${collection.owner?.slug ? `?user=${encodeURIComponent(collection.owner.slug)}` : ""}` and render a small `Lock` + `"Chỉ mình tôi"` pill when `collection.visibility === "private"`.
- Update `HomePage.tsx`, `FeedPage.tsx`, `BookDetailPage.tsx` links to `/shelf/${slug}?user=...`.

- [ ] **Step 4: Run Vitest on updated pages**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && pnpm test -- --run src/app/\(frontend\)/_components/CollectionDetailPage src/app/\(frontend\)/_components/ProfilePage src/app/\(frontend\)/_components/HomePage src/app/\(frontend\)/_components/FeedPage`
Expected: PASS.

- [ ] **Step 5: Commit in `ob_web`**

```bash
cd /Users/nhan/learning/ob_v2/ob_web
git add src/app/_domains/collections/ src/app/\(frontend\)/
git commit -m "feat(web): migrate collections client to /api/v1/tags and /shelf/:slug routing"
```

---

### Task 6: Facebook-Style `SaveBookModal` (`CollectionListView`, `CreateCollectionView`, `ShelfSelector`) (`ob_web`)

**Files:**
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/CollectionListView.tsx`
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/CreateCollectionView.tsx`
- Create: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/SaveBookModal.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/ShelfSelector.tsx`
- Modify: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/index.ts`
- Test: `/Users/nhan/learning/ob_v2/ob_web/src/app/_domains/collections/components/__tests__/SaveBookModal.test.tsx`

**Interfaces:**
- Consumes: `useMyShelves`, `collectionsApi.toggleBookInCollection`, `collectionsApi.createCollection` from Task 5; `@components/ui/dialog`, `@components/ui/button`, `@components/ui/input`.
- Produces:
  - `ShelfSelector({ bookId }: { bookId: number })`
  - `SaveBookModal({ bookId, open, onOpenChange }: { bookId: number; open: boolean; onOpenChange: (open: boolean) => void })`

- [ ] **Step 1: Write failing tests in `SaveBookModal.test.tsx`**

Test cases:
1. Unauthenticated click on `Lưu sách` calls `openLoginModal()` and does NOT open `SaveBookModal`.
2. Authenticated click opens `SaveBookModal` showing `"Thêm vào bộ sưu tập"` with `Đã đọc` and `Yêu thích` first, followed by user's collections (`System design`), privacy label (`Công khai` / `Chỉ mình tôi`), and `+ Bộ sưu tập mới`.
3. Multi-select optimistic toggle: clicking `Đã đọc` and then `System design` checks both, keeps modal open, and calls `toggleBookInCollection` for each.
4. Rapid duplicate click guard: clicking the same shelf twice while the first promise is pending invokes `toggleBookInCollection` only once; on rejection, rolls back `has_book` and `books_count` and shows error toast. *(Review Focus #5)*
5. Create new collection flow: clicking `Bộ sưu tập mới` switches to `"Tạo bộ sưu tập"`, filling `"Sức khoẻ"`, selecting `"Chỉ mình tôi"`, clicking `"Tạo"` calls `createCollection({ name: "Sức khoẻ", visibility: "private", book_id: bookId })` and returns to list view.
6. Conflict error (`409`) displays inline error message under the name input without closing the modal.

- [ ] **Step 2: Run Vitest to verify tests fail**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && pnpm test -- --run src/app/_domains/collections/components/__tests__/SaveBookModal.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement `CollectionListView.tsx`, `CreateCollectionView.tsx`, `SaveBookModal.tsx`, and refactor `ShelfSelector.tsx`**

- `CollectionListView`: renders scrollable list (`max-h-[360px] overflow-y-auto`), `48×48` rounded thumbnail (`cover_image_url` or `BookCheck`/`Heart`/`Bookmark` icon on `#F7F4ED`), name + privacy/count subtitle, green checkmark when `has_book`, disabled state for in-flight `pendingSlugs`, and fixed footer with `+ Bộ sưu tập mới`.
- `CreateCollectionView`: autofocused `"Tên"` input (placeholder `"Đặt tên cho bộ sưu tập của bạn..."`, 2–100 chars), inline error display, two-option visibility pill (`Công khai` default / `Chỉ mình tôi`), and `Hủy` / `Tạo` buttons.
- `SaveBookModal`: Radix `Dialog` managing `view: "list" | "create"`, resetting `view` to `"list"` when closed, managing `pendingSlugs: Set<string>` and React Query optimistic updates + rollback on `["my-shelves", bookId]`, and invalidating `["collections"]`, `["collection"]`, `["book"]` on success.
- `ShelfSelector`: renders `Đã lưu` (`BookmarkCheck`) when any item in `useMyShelves(bookId, isAuthenticated)` has `has_book`, otherwise `Lưu sách` (`BookmarkPlus`), and toggles `SaveBookModal`.

- [ ] **Step 4: Run full `ob_web` test suite & typecheck**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && pnpm test -- --run && pnpm tsc --noEmit`
Expected: All tests PASS and 0 TypeScript errors.

- [ ] **Step 5: Commit in `ob_web`**

```bash
cd /Users/nhan/learning/ob_v2/ob_web
git add src/app/_domains/collections/
git commit -m "feat(web): build Facebook-style SaveBookModal with multi-select and inline creation"
```
