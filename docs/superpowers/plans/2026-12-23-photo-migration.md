# Polymorphic `Photo` Model & Legacy Image Migration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace `book_attachments` with a polymorphic `photos` table, resolve relative image paths via `media.photo_host` (`PHOTO_HOST`), backfill legacy `Shoppe::Product`, `Post` (`ProductReview`), and `User` images, and expose resolved photo URLs in `Book`, `Review`, `User`, `Collection`, and `Search` API responses.

**Architecture:** Relative paths (`uploads/attachments/<id>/<file>`) are stored in PostgreSQL (`photos`, `books.cover_image_url`, `users.avatar_url`) while `media.photo_host` lives in `config/settings.yml` / `PHOTO_HOST`. A `photos` module provides batch `sqlc` queries via `contracts.PhotoReader`, and `mediakit.ResolveURL` resolves relative paths to full CDN URLs at the handler/DTO boundary while leaving `http://`/`https://` OAuth URLs untouched.

**Tech Stack:** Go, Gin, pgx/v5, sqlc, goose, koanf, caarlos0/env, PostgreSQL.

**Spec:** `docs/superpowers/specs/2026-12-23-photo-migration-design.md`

## Global Constraints

- Store relative paths (`uploads/attachments/<legacy_id>/<file>` and `uploads/attachments/<legacy_id>/thumb_<file>`) in DB; never store the CDN prefix in `photos.file_path` or `photos.thumb_path`.
- Default `media.photo_host` is `https://obook-assets.sgp1.cdn.digitaloceanspaces.com` in `config/settings.yml`, overridable by `PHOTO_HOST` env var.
- `photos.attachable_type` MUST be restricted to `('book', 'review', 'user')`; `photos.role` MUST be restricted to `('photo', 'cover', 'avatar', 'wall_cover')`.
- Excluded legacy types: `BookDetail`, `Shop`, `Chat`, `SitemapUpload`, `fb_images`, and `attachable_type IS NULL`.
- All `backfill` writes MUST be idempotent (`OVERRIDING SYSTEM VALUE` + `ON CONFLICT (id) DO NOTHING`).
- Run `make sqlc`, `make test`, and `make lint` cleanly before final completion.

## Review Focus

- **External OAuth avatars (`http://` / `https://`)**: `mediakit.ResolveURL` must return already-qualified URLs unchanged instead of prepending `photo_host`.
- **Legacy `Shoppe::Product` sibling rows**: A `product_key` can have multiple `shoppe_products.id` rows where an older `sp.id` holds the attachment; `prodIDToBookID` must map all active `sp.id`s for each `product_key`, not just the latest `sp.id`.
- **Orphan / empty `file` rows in `shoppe_attachments`**: Rows with empty `file`, unmapped `attachable_id`, or excluded `attachable_type` (`BookDetail`, `Chat`, `SitemapUpload`) must be skipped cleanly without failing the batch.
- **Re-running backfill**: Re-running `cmd/backfill` against an already-migrated DB must not duplicate `photos` rows or overwrite `users.avatar_url` with `""` when no `Avatar` attachment exists.
- **N+1 queries on review feeds**: `ReviewDTO.Photos` and `CoverImageURL` on list/feed endpoints must be batch-loaded via `attachable_id = ANY($2::bigint[])`, not queried per review.

---

### Task 1: Config `media.photo_host` & `mediakit.ResolveURL`

**Files:**
- Modify: `config/settings.yml`
- Modify: `.env.example`
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`
- Create: `internal/platform/mediakit/url.go`
- Create: `internal/platform/mediakit/url_test.go`

**Interfaces:**
- Produces:
  - `config.Config.PhotoHost string`
  - `mediakit.ResolveURL(photoHost, path string) string`

- [ ] **Step 1: Write failing tests for `mediakit.ResolveURL` and `Config.PhotoHost`**

In `internal/platform/mediakit/url_test.go`, write `TestResolveURL` covering:
- `("", "") == ""`
- `("https://obook-assets.sgp1.cdn.digitaloceanspaces.com", "") == ""`
- `("https://obook-assets.sgp1.cdn.digitaloceanspaces.com/", "/uploads/attachments/1/a.jpg") == "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/uploads/attachments/1/a.jpg"`
- `("https://obook-assets.sgp1.cdn.digitaloceanspaces.com", "https://lh3.googleusercontent.com/a/123") == "https://lh3.googleusercontent.com/a/123"`
- `("https://obook-assets.sgp1.cdn.digitaloceanspaces.com", "http://graph.facebook.com/123/picture") == "http://graph.facebook.com/123/picture"`
- `("", "uploads/attachments/1/a.jpg") == "uploads/attachments/1/a.jpg"`

In `internal/config/config_test.go`, add a test asserting `cfg.PhotoHost` defaults to `https://obook-assets.sgp1.cdn.digitaloceanspaces.com` from `settings.yml` and can be overridden via `PHOTO_HOST`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/platform/mediakit/... ./internal/config/...`
Expected: FAIL (package `mediakit` does not exist; `Config.PhotoHost` undefined).

- [ ] **Step 3: Implement `mediakit.ResolveURL` and `Config.PhotoHost`**

- Create `internal/platform/mediakit/url.go` with `ResolveURL(photoHost, path string) string`.
- Add `media.photo_host: "https://obook-assets.sgp1.cdn.digitaloceanspaces.com"` to `config/settings.yml` and `PHOTO_HOST=` to `.env.example`.
- Update `internal/config/config.go` (`yamlSettings.Media`, `envSecrets.PhotoHost`, `Config.PhotoHost`) so `PHOTO_HOST` overrides `media.photo_host` when non-empty.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test -race ./internal/platform/mediakit/... ./internal/config/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add config/settings.yml .env.example internal/config/config.go internal/config/config_test.go internal/platform/mediakit/
git commit -m "feat(config): add media.photo_host setting and mediakit.ResolveURL helper"
```

---

### Task 2: Database Migration `00010_create_photos_table.sql`

**Files:**
- Create: `migrations/00010_create_photos_table.sql`
- Modify: `internal/app/api_integration_test.go` (replace `book_attachments` with `photos` in `TRUNCATE`)
- Modify: `internal/modules/books/store/integration_test.go` (replace `book_attachments` with `photos` in `TRUNCATE`)

**Interfaces:**
- Produces: SQL table `photos` and index `idx_photos_attachable`; drops `book_attachments`.

- [ ] **Step 1: Create `migrations/00010_create_photos_table.sql`**

Write `-- +goose Up` creating `photos` (with `CHECK (attachable_type IN ('book', 'review', 'user'))`, `CHECK (role IN ('photo', 'cover', 'avatar', 'wall_cover'))`, `idx_photos_attachable`) and `DROP TABLE IF EXISTS book_attachments;`.
Write `-- +goose Down` dropping `photos` and recreating `book_attachments` cleanly.

- [ ] **Step 2: Update integration test `TRUNCATE` statements**

Replace `book_attachments` with `photos` in `internal/app/api_integration_test.go` and `internal/modules/books/store/integration_test.go`.

- [ ] **Step 3: Verify migration against local dev/test DB**

Run: `make migrate-up && make sqlc`
Expected: Migration applies cleanly and `sqlc vet && sqlc generate` succeeds.

- [ ] **Step 4: Commit**

```bash
git add migrations/00010_create_photos_table.sql internal/app/api_integration_test.go internal/modules/books/store/integration_test.go
git commit -m "feat(db): replace book_attachments with polymorphic photos table"
```

---

### Task 3: `photos` Module Store, `sqlc` Queries & `contracts.PhotoReader`

**Files:**
- Modify: `sqlc.yaml` (add `internal/modules/photos/store/queries` entry)
- Modify: `internal/contracts/` (add `Photo` & `PhotoReader` interface)
- Create: `internal/modules/photos/store/queries/photos.sql`
- Generate: `internal/modules/photos/store/gen/` (via `make sqlc`)
- Create: `internal/modules/photos/module.go`
- Create: `internal/modules/photos/store/integration_test.go`

**Interfaces:**
- Produces:
  - `contracts.Photo` (`ID`, `AttachableType`, `AttachableID`, `Role`, `FilePath`, `ThumbPath`, `Width`, `Height`, `Nth`)
  - `contracts.PhotoReader` (`ListByAttachable(ctx, attachableType string, attachableID int64) ([]Photo, error)`, `ListByAttachableIDs(ctx, attachableType string, attachableIDs []int64) (map[int64][]Photo, error)`)
  - `photos.New(deps photos.Deps) *photos.Module` with `PublicReader() contracts.PhotoReader`

- [ ] **Step 1: Add `contracts.Photo` and `contracts.PhotoReader`**

Define `Photo` struct and `PhotoReader` interface in `internal/contracts/photos.go`.

- [ ] **Step 2: Write `photos.sql` and register in `sqlc.yaml`**

Add `ListPhotosByAttachable` and `ListPhotosByAttachableIDs` (`WHERE attachable_type = $1 AND attachable_id = ANY($2::bigint[]) ORDER BY attachable_id, nth ASC, id ASC`) in `internal/modules/photos/store/queries/photos.sql`, register in `sqlc.yaml`, and run `make sqlc`.

- [ ] **Step 3: Implement `internal/modules/photos/module.go` & write integration test**

Implement `PublicReader()` wrapping `gen.New(pool)` and grouping `ListPhotosByAttachableIDs` into `map[int64][]contracts.Photo`.
Write `internal/modules/photos/store/integration_test.go` verifying ordering (`nth ASC, id ASC`) and batch grouping across multiple IDs.

- [ ] **Step 4: Run tests & `sqlc`**

Run: `make sqlc && go test -race ./internal/modules/photos/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add sqlc.yaml internal/contracts/photos.go internal/modules/photos/
git commit -m "feat(photos): add photos module, sqlc queries, and PhotoReader contract"
```

---

### Task 4: Legacy Backfill for `photos` & Hot-Path Sync

**Files:**
- Create: `internal/backfill/photo_mapper.go`
- Create: `internal/backfill/photo_mapper_test.go`
- Modify: `internal/backfill/runner.go`

**Interfaces:**
- Consumes: `photos` table, `books`, `users`, `reviews`
- Produces:
  - `MapAttachmentTarget(attachableType, stiType string) (targetType, role string, ok bool)`
  - `BuildAttachmentPaths(id int64, file string) (filePath, thumbPath string)`
  - Updated `Runner.Run` populating `photos` and syncing `books.cover_image_url` + `users.avatar_url`.

- [ ] **Step 1: Write failing unit tests in `internal/backfill/photo_mapper_test.go`**

Test `MapAttachmentTarget` and `BuildAttachmentPaths`:
- `("Shoppe::Product", "")` → `("book", "photo", true)`
- `("Post", "CoverImage")` → `("review", "cover", true)`
- `("Post", "Photo")` → `("review", "photo", true)`
- `("User", "Avatar")` → `("user", "avatar", true)`
- `("User", "WallCoverImage")` → `("user", "wall_cover", true)`
- `("User", "CoverImage")` → `("user", "cover", true)`
- `("BookDetail", "")`, `("Chat", "Photo")`, `("Shop", "Avatar")`, `("", "SitemapUpload")` → `("", "", false)`
- `BuildAttachmentPaths(217748, "cover.png")` → `("uploads/attachments/217748/cover.png", "uploads/attachments/217748/thumb_cover.png")`
- `BuildAttachmentPaths(217748, "")` → `("", "")`

- [ ] **Step 2: Run unit test to verify failure**

Run: `go test ./internal/backfill/...`
Expected: FAIL (functions undefined).

- [ ] **Step 3: Implement `photo_mapper.go` and update `runner.go`**

- Implement `MapAttachmentTarget` and `BuildAttachmentPaths` in `internal/backfill/photo_mapper.go`.
- In `internal/backfill/runner.go`:
  - Update `migrateUsers` to return `userIDs map[int64]struct{}` (or track migrated user IDs).
  - Update `migrateBooks` so `prodIDToBookID` maps **all** active `shoppe_products` rows matching each `product_key` to `bookID` (and remove the broken `sa.file` subquery from `migrateBooks`).
  - Add `migratePhotos(ctx, prodIDToBookID, reviewIDs, userIDs)` querying `shoppe_attachments` for `attachable_type IN ('Shoppe::Product', 'Post', 'User')` with non-empty `file`, mapping via `MapAttachmentTarget` + `BuildAttachmentPaths`, inserting into `photos` with `OVERRIDING SYSTEM VALUE ON CONFLICT (id) DO NOTHING`.
  - Add `syncPrimaryPhotos(ctx)` updating `books.cover_image_url` from the first `book` photo (`ORDER BY nth ASC, id ASC`) and `users.avatar_url` from the latest `user` `avatar` photo (`ORDER BY id DESC`).
  - Replace `"book_attachments"` with `"photos"` in `syncSequences`.

- [ ] **Step 4: Run backfill tests**

Run: `go test -race ./internal/backfill/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/backfill/photo_mapper.go internal/backfill/photo_mapper_test.go internal/backfill/runner.go
git commit -m "feat(backfill): migrate Shoppe::Product, Post, and User attachments to photos"
```

---

### Task 5: Wire `PhotoHost` & `PhotoReader` into API Modules & DTOs

**Files:**
- Modify: `internal/app/api.go`
- Modify: `internal/modules/books/module.go`, `internal/modules/books/handler/dto.go`, `internal/modules/books/handler/handler.go`
- Modify: `internal/modules/reviews/module.go`, `internal/modules/reviews/handler/dto.go`, `internal/modules/reviews/handler/handler.go`
- Modify: `internal/modules/auth/module.go`, `internal/modules/auth/handler/` (resolve `AvatarURL` with `PhotoHost`)
- Modify: `internal/modules/collections/module.go`, `internal/modules/collections/handler/` (resolve `CoverImageURL` with `PhotoHost`)
- Modify: `internal/modules/search/module.go`, `internal/modules/search/handler/` (resolve `CoverImageURL` with `PhotoHost`)

**Interfaces:**
- Consumes: `cfg.PhotoHost`, `photosMod.PublicReader()`, `mediakit.ResolveURL`
- Produces:
  - `BookDTO.CoverImageURL`, `UserProfileDTO.AvatarURL`, `ReviewBookDTO.CoverImageURL`, `ReviewUserDTO.AvatarURL`, `CollectionBookDTO.CoverImageURL`, `SearchBookDTO.CoverImageURL` all resolved via `mediakit.ResolveURL(photoHost, ...)`
  - `BookDetailDTO.Photos []PhotoDTO`
  - `ReviewDTO.CoverImageURL string` and `ReviewDTO.Photos []PhotoDTO` (batch-loaded via `PhotoReader.ListByAttachableIDs` for feed/list endpoints)

- [ ] **Step 1: Wire `photosMod` and `cfg.PhotoHost` in `internal/app/api.go` and module `Deps`**

Add `PhotoHost string` to `auth.Deps`, `books.Deps`, `reviews.Deps`, `collections.Deps`, `search.Deps`, and `PhotoReader contracts.PhotoReader` to `books.Deps` and `reviews.Deps`.

- [ ] **Step 2: Update DTOs & handlers to resolve URLs and attach `Photos`**

- Add `PhotoDTO` (`ID`, `Role`, `URL`, `ThumbURL`, `Width`, `Height`, `Nth`) in `books/handler/dto.go` and `reviews/handler/dto.go` (or shared `contracts.PhotoDTO` if preferred).
- In `books/handler`: resolve `CoverImageURL` / `AvatarURL` with `mediakit.ResolveURL`, and populate `BookDetailDTO.Photos` using `PhotoReader.ListByAttachable(ctx, "book", book.ID)`.
- In `reviews/handler`: resolve `ReviewBookDTO.CoverImageURL` and `ReviewUserDTO.AvatarURL` with `mediakit.ResolveURL`, batch-load review photos via `PhotoReader.ListByAttachableIDs(ctx, "review", reviewIDs)`, set `ReviewDTO.CoverImageURL` from the `cover` role photo (or empty string) and `ReviewDTO.Photos` from the `photo` role photos.
- In `auth/handler`, `collections/handler`, `search/handler`: resolve `AvatarURL` and `CoverImageURL` with `mediakit.ResolveURL`.

- [ ] **Step 3: Add/update unit & integration tests verifying resolved URLs & review/book photos**

Ensure `api_integration_test.go` and module handler tests assert that relative DB paths are returned with `cfg.PhotoHost` prepended while `https://...` OAuth avatars are unchanged.

- [ ] **Step 4: Run full verification suite**

Run: `make test && make lint`
Expected: All tests pass with `-race` and `golangci-lint` reports zero issues.

- [ ] **Step 5: Commit**

```bash
git add internal/app/api.go internal/modules/
git commit -m "feat(api): resolve photo URLs via photo_host and expose book/review photos"
```
