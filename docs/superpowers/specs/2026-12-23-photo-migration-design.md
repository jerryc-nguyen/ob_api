# Design Spec: Polymorphic `Photo` Model & Legacy Image Migration

**Date:** 2026-12-23
**Status:** Draft for Review
**Target Repo:** `ob_api` (`/Users/nhan/learning/ob_v2/ob_api`)
**Source Repo:** `obook-web` (`/Users/nhan/learning/obook-web`)

---

## 1. Context & Problem Statement

In `obook-web`, images are stored in `shoppe_attachments` (`Shoppe::Attachment` with CarrierWave on DigitalOcean Spaces under `uploads/attachments/<id>/<file>` and `thumb_<file>`). Currently in `ob_api`:
- `internal/backfill/runner.go` only queries `sa.file` (raw filename without `uploads/attachments/<id>/`), only checks the latest `shoppe_products.id` per `product_key` (missing attachments on sibling `sp.id` rows with the same `product_key`), and never populates `book_attachments`.
- `reviews` has no image/photo storage or DTO fields at all (`ProductReview` in legacy has both `CoverImage` and `Photo` attachments on `attachable_type = 'Post'`).
- `users.avatar_url` only backfills `oauth_avatar`, ignoring `User` `Avatar`, `WallCoverImage`, and `CoverImage` attachments.

Legacy DB inspection (`obook_prod_27_06_2022`, 196,298 rows in `shoppe_attachments`) confirmed:
- `fb_images` / `fb_photo?` has **0** rows (no Facebook image migration logic needed).
- **100%** of rows have `file` populated.
- In-scope `attachable_type` values:
  - `Shoppe::Product` (162,721 rows; covers 129,687 / 130,189 distinct `product_key`s = 99.6%)
  - `Post` (`ProductReview` only: 1,101 `CoverImage` + 129 `Photo`)
  - `User` (4,313 `Avatar` + 342 `WallCoverImage` + 203 `CoverImage`)
- Out-of-scope (excluded): `BookDetail`, `Shop`, `Chat`, `SitemapUpload`, and orphan rows (`attachable_type IS NULL`).

---

## 2. Goals & Non-Goals

### Goals
1. Introduce a polymorphic `photos` table (`attachable_type`, `attachable_id`, `role`) in `ob_api` replacing the unused `book_attachments` table, supporting `book`, `review`, and `user` now and extensible to future entities.
2. Store relative paths (`file_path`, `thumb_path`) in PostgreSQL without hardcoding the CDN host.
3. Configure `media.photo_host` in `config/settings.yml` (overridable via `PHOTO_HOST` env var, default `https://obook-assets.sgp1.cdn.digitaloceanspaces.com`) and resolve full URLs in API responses.
4. Keep `books.cover_image_url` and `users.avatar_url` synced as hot-path columns for fast list/search/feed queries.
5. Update `internal/backfill/runner.go` to idempotently backfill `photos` and sync `books.cover_image_url` and `users.avatar_url`.
6. Expose photos in `Book`, `Review`, and `User` API DTOs.

### Non-Goals
- Copying or re-uploading files from DigitalOcean Spaces (files remain in place).
- Handling `fb_images` (0 records in legacy DB).
- Migrating `BookDetail`, `Shop`, or `Chat` attachments.
- Implementing new upload endpoints (this spec covers schema, URL resolution, backfill, and read DTOs).

---

## 3. Architecture & Data Model

### 3.1 Database Migration (`migrations/00010_create_photos_table.sql`)
- Drop unused `book_attachments` table (empty in current schema; all references in `runner.go` and tests updated to `photos`).
- Create `photos`:

```sql
CREATE TABLE photos (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attachable_type TEXT NOT NULL CHECK (attachable_type IN ('book', 'review', 'user')),
    attachable_id BIGINT NOT NULL,
    role TEXT NOT NULL DEFAULT 'photo' CHECK (role IN ('photo', 'cover', 'avatar', 'wall_cover')),
    file_path TEXT NOT NULL,
    thumb_path TEXT NOT NULL DEFAULT '',
    file_name TEXT NOT NULL DEFAULT '',
    file_type TEXT NOT NULL DEFAULT '',
    file_size INTEGER NOT NULL DEFAULT 0,
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    nth INTEGER NOT NULL DEFAULT 0,
    uploader_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_photos_attachable
    ON photos (attachable_type, attachable_id, role, nth, id);
```

### 3.2 Path & Role Mapping
For each eligible row `(id, file)` in `shoppe_attachments`:
- `file_path = fmt.Sprintf("uploads/attachments/%d/%s", id, file)`
- `thumb_path = fmt.Sprintf("uploads/attachments/%d/thumb_%s", id, file)`

| Legacy `attachable_type` | Legacy `type` (STI) | `photos.attachable_type` | `photos.role` | `photos.attachable_id` |
|---|---|---|---|---|
| `Shoppe::Product` | `""` | `book` | `photo` | `books.id` (via `product_key`) |
| `Post` (`ProductReview`) | `CoverImage` | `review` | `cover` | `reviews.id` (= `posts.id`) |
| `Post` (`ProductReview`) | `Photo` | `review` | `photo` | `reviews.id` (= `posts.id`) |
| `User` | `Avatar` | `user` | `avatar` | `users.id` |
| `User` | `WallCoverImage` | `user` | `wall_cover` | `users.id` |
| `User` | `CoverImage` | `user` | `cover` | `users.id` |

### 3.3 Hot-Path Sync Rules
- **`books.cover_image_url`**: Stores `file_path` of the book's primary photo (lowest `nth`, then lowest `id` across all `Shoppe::Product` rows sharing `product_key`).
- **`users.avatar_url`**: Stores `file_path` of the user's latest `Avatar` photo if present; otherwise retains `oauth_avatar` (full `https://...` URL from OAuth provider).

---

## 4. Configuration & URL Resolution

### 4.1 Config (`config/settings.yml` & `internal/config/config.go`)
Add `media` section in `config/settings.yml`:
```yaml
media:
  photo_host: "https://obook-assets.sgp1.cdn.digitaloceanspaces.com"
```
Allow optional env override `PHOTO_HOST` in `internal/config/config.go` (`Config.PhotoHost string`).

### 4.2 URL Resolver (`internal/platform/mediakit/url.go`)
Provide `ResolveURL(photoHost, path string) string`:
1. Trim whitespace; if `path == ""`, return `""`.
2. If `path` starts with `http://` or `https://` (e.g., Google/Facebook `oauth_avatar`), return `path` unchanged.
3. Otherwise return `strings.TrimRight(photoHost, "/") + "/" + strings.TrimLeft(path, "/")`.

---

## 5. Backfill Design (`internal/backfill/runner.go`)

1. **`migrateBooks`**:
   - Keep `DISTINCT ON (sp.product_key)` for `books` row creation, and build `prodIDToBookID[sp.id] = bookID` for **all** active `shoppe_products` rows (not just the latest `sp.id` per `product_key`) so attachments on any `sp.id` of that `product_key` resolve to the canonical `book_id`.
2. **`migratePhotos`**:
   - **Book photos**: Query `shoppe_attachments` where `attachable_type = 'Shoppe::Product'` and `file <> ''`, map `attachable_id` via `prodIDToBookID`, insert into `photos` with `OVERRIDING SYSTEM VALUE` and `ON CONFLICT (id) DO NOTHING`.
   - **Review photos**: Query `shoppe_attachments` where `attachable_type = 'Post'` and `type IN ('CoverImage', 'Photo')` and `file <> ''`, filter by `reviewIDs`, insert into `photos`.
   - **User photos**: Query `shoppe_attachments` where `attachable_type = 'User'` and `type IN ('Avatar', 'WallCoverImage', 'CoverImage')` and `file <> ''`, filter by migrated `userIDs`, insert into `photos`.
3. **Sync hot-path columns**:
   - Update `books.cover_image_url` from the first `photos` row (`attachable_type = 'book'`, `ORDER BY nth ASC, id ASC`) where `cover_image_url = ''` or needs refresh.
   - Update `users.avatar_url` from the latest `photos` row (`attachable_type = 'user'`, `role = 'avatar'`, `ORDER BY id DESC`) when present.
4. **Sequence sync**:
   - Replace `"book_attachments"` with `"photos"` in `syncSequences`.
5. **Re-runnable / Idempotent**:
   - Preserving `shoppe_attachments.id` + `ON CONFLICT (id) DO NOTHING` allows safe re-runs on existing DBs without duplicating rows.

---

## 6. API & Module Integration

1. **Shared `Photo` module or query helper (`internal/modules/photos`)**:
   - Provides sqlc queries to fetch photos by `(attachable_type, attachable_id)` and batch-fetch by `(attachable_type, attachable_ids[])` to avoid N+1 queries in feeds/lists.
   - Shared `PhotoDTO`:
     ```go
     type PhotoDTO struct {
         ID        int64  `json:"id"`
         Role      string `json:"role"`
         URL       string `json:"url"`
         ThumbURL  string `json:"thumb_url"`
         Width     int32  `json:"width"`
         Height    int32  `json:"height"`
         Nth       int32  `json:"nth"`
     }
     ```
2. **Books**:
   - `BookDTO.CoverImageURL` resolved via `mediakit.ResolveURL(photoHost, b.CoverImageURL)`.
   - `BookDetailDTO` adds `Photos []PhotoDTO` (`json:"photos"`).
3. **Reviews**:
   - `ReviewBookDTO.CoverImageURL` & `ReviewUserDTO.AvatarURL` resolved via `mediakit.ResolveURL`.
   - `ReviewDTO` adds `CoverImageURL string` (`json:"cover_image_url"`) and `Photos []PhotoDTO` (`json:"photos"`), batch-loaded for feed/list endpoints.
4. **Collections & Search**:
   - Resolve `CoverImageURL` via `mediakit.ResolveURL(photoHost, ...)`.
5. **Users / Auth**:
   - `UserProfileDTO.AvatarURL` resolved via `mediakit.ResolveURL(photoHost, ...)` and optionally `WallCoverURL string` (`json:"wall_cover_url"`).

---

## 7. Testing Strategy

- **Unit tests**:
  - `mediakit.ResolveURL`: empty path, relative path, leading/trailing slashes, already-qualified `http://`/`https://` URLs.
  - `backfill` photo mapper: `Shoppe::Product`, `Post` (`CoverImage` / `Photo`), `User` (`Avatar` / `WallCoverImage` / `CoverImage`), excluded types (`BookDetail`, `Chat`, `SitemapUpload`), `file_path` / `thumb_path` formatting.
- **Integration tests**:
  - Migration `00010_create_photos_table.sql` up/down.
  - `photos` store batch queries.
  - `books` / `reviews` handler responses return resolved `photo_host` URLs.
