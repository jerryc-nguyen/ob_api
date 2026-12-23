# Design Spec: Medium-Style Book Review Editor (Web + Mobile-Ready)

- **Date:** 2026-12-23
- **Status:** Draft for Review
- **Repos:** `ob_api` (Go / Gin / PostgreSQL / sqlc / River) and `ob_web` (Next.js 16 / React 19 / Tailwind CSS v4)

---

## 1. Overview & Goals

### Problem
Clicking **Viết Review** on `BookDetailPage.tsx` currently navigates to `/books/[slug]/review`, which renders a plain `<input>` + `<textarea>` form with no rich formatting, no inline image support, and no server-side drafts.

### Intended Outcome
Upgrade the book review authoring experience into a **Medium-style rich-text editor** on `/books/[slug]/review` that:
1. Provides a distraction-free editorial writing experience (selection bubble toolbar, `+` block inserter, markdown shortcuts, inline images with captions).
2. Persists content in a **portable canonical JSON format (`content_json`)** alongside sanitized `content_html` and plain-text `content` so future **mobile apps** (React Native / Flutter / native iOS & Android) can render natively without WebView and edit reviews losslessly.
3. Supports **inline image upload** directly to **DigitalOcean Spaces (S3-compatible)** via a 2-step `sign-s3` + `track-uploaded-url` flow with full asset lifecycle tracking (`pending` / `attached` / `orphaned`).
4. Supports **server-side drafts** (`draft` / `published`) with debounced auto-save so users can resume writing across devices.

### Scope Boundaries
- **In Scope (v1):** Book reviews only (attached to a single book via `/books/[slug]/review`).
- **Out of Scope (deferred):** Standalone blog posts without a book, topic/tag taxonomy, multi-book embeds, orphan image cleanup cron job (schema supports it, job deferred), multiple reviews per user per book.
- **Extensibility:** The rich-text editor component (`src/components/rich-editor/MediumEditor.tsx`) and upload module (`internal/modules/uploads`) are designed as reusable, domain-agnostic units so future blog posts can reuse them without refactoring.

---

## 2. Data Model & Content Schema (`ob_api`)

### 2.1 Migration: Extend `reviews` Table
Add three columns to `reviews`:

```sql
ALTER TABLE reviews
  ADD COLUMN content_json JSONB,
  ADD COLUMN status TEXT NOT NULL DEFAULT 'published'
    CHECK (status IN ('draft', 'published')),
  ADD COLUMN published_at TIMESTAMPTZ;

-- Backfill published_at for existing published reviews
UPDATE reviews SET published_at = created_at WHERE status = 'published' AND published_at IS NULL;

-- Enforce at most one active original review (draft or published) per user per book
CREATE UNIQUE INDEX uq_reviews_user_book_origin_active
  ON reviews (user_id, book_id)
  WHERE confirmed_origin = true AND deleted_at IS NULL;

-- Optimize public feeds and book review listings
CREATE INDEX idx_reviews_published_created
  ON reviews (published_at DESC, id DESC)
  WHERE status = 'published' AND deleted_at IS NULL;

CREATE INDEX idx_reviews_book_published
  ON reviews (book_id, published_at DESC, id DESC)
  WHERE status = 'published' AND deleted_at IS NULL;
```

### 2.2 Visibility & Rating Rules
- **Public queries** (`ListFeeds`, `ListBookReviews`, `GetBookRatingStats`, user public profile reviews, `search_documents` indexing) **MUST** filter `status = 'published' AND deleted_at IS NULL`.
- **Single review fetch** (`GET /api/v1/reviews/:id`):
  - If `status = 'published'`: visible to everyone.
  - If `status = 'draft'`: visible **only** when `actor.UserID == review.UserID`; otherwise return `404 Not Found`.
- **Rating recalculation job** (`ReviewRatingChangedArgs`):
  - Enqueued only when a review is published, updated while published, unpublished/deleted, or transitions `draft -> published`.
  - Saving or updating a `draft` does **not** enqueue a rating recalculation.

### 2.3 Canonical Content JSON Schema (Web & Mobile Contract)
`content_json` stores a ProseMirror/Tiptap JSON document restricted to a small, strictly validated schema so any mobile client can implement a native renderer in ~100 lines of code:

- **Allowed Block Nodes:**
  - `doc` (root)
  - `paragraph`
  - `heading` (`attrs: { level: 2 | 3 }`)
  - `blockquote`
  - `bulletList`, `orderedList`, `listItem`
  - `horizontalRule`
  - `image` (`attrs: { src: string, alt?: string, caption?: string, width?: number, height?: number, uploadId?: number }`)
  - `hardBreak`
- **Allowed Inline Marks:**
  - `bold`
  - `italic`
  - `link` (`attrs: { href: string }`, only `http://` or `https://`)

**Server-side processing on Create / Update:**
1. If `content_json` is provided:
   - Validate root `type == "doc"` and recursively verify all node/mark types against the whitelist above (reject unknown/unsafe types with `422 Validation`).
   - Extract plain text from `content_json` into `reviews.content` (used for feed excerpts, search indexing, and reading-time calculation).
   - Sanitize `content_html` (either sent by client or rendered from `content_json`) with `bluemonday` using an expanded UGC editorial policy allowing: `p`, `br`, `strong`, `em`, `b`, `i`, `h2`, `h3`, `blockquote`, `ul`, `ol`, `li`, `hr`, `figure`, `figcaption`, `a` (`href`, `target`, `rel`), `img` (`src`, `alt`, `width`, `height`).
2. Legacy fallback: if `content_json` is omitted (old clients), accept `content` text as before and set `content_html = content`.
3. Validation by `status`:
   - `status = 'draft'`: `title`, `content`, and `vote_star` (`0..5`) may be empty/zero as long as at least one of `title` or `content` has non-empty content (or an existing draft is being updated).
   - `status = 'published'`: non-empty content is required and `vote_star` must be `1..5`. If `published_at` is `NULL`, set `published_at = now()`.

### 2.4 Review API Endpoints (`ob_api`)
- **`GET /api/v1/books/:slug/my-review`** *(New, Auth required)*
  - Returns the authenticated user's active original review for the book (`draft` or `published`), or `data: null` if none exists.
  - Eliminates the current fragile pattern of scanning page 1 of public `bookReviews` on the client.
- **`POST /api/v1/reviews`** *(Extended, Auth required)*
  - Request adds optional `content_json` (`json.RawMessage`), `content_html` (`string`), and `status` (`"draft" | "published"`, defaults to `"published"` for backward compatibility).
  - If an active original review already exists for `(user_id, book_id)`, return `409 Conflict` (or client should call `PATCH /api/v1/reviews/:id` once it has the ID).
- **`PATCH /api/v1/reviews/:id`** *(Extended, Auth required, owner only)*
  - Request adds optional `content_json`, `content_html`, and `status` (`"draft" | "published"`).
  - Supports transitioning `draft -> published` (sets `published_at = now()` if null and enqueues rating job).
  - Does not allow silently reverting `published -> draft` unless explicitly sent (supported cleanly if needed, recalculates rating).
- **`ReviewDTO`** *(Extended response)*
  - Adds `status` (`"draft" | "published"`), `published_at` (`*time.Time`), and `content_json` (`json.RawMessage`, omitted when `NULL`), keeping `safe_content_html` and all existing fields intact.

---

## 3. Image Upload & Asset Control (`ob_api`)

### 3.1 Migration: `uploaded_images` Table
Create a dedicated table to track every client-uploaded image independently of legacy `photos`:

```sql
CREATE TABLE uploaded_images (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    folder TEXT NOT NULL,
    s3_key TEXT NOT NULL UNIQUE,
    s3_url TEXT NOT NULL UNIQUE,
    file_name TEXT NOT NULL DEFAULT '',
    file_size BIGINT NOT NULL DEFAULT 0,
    content_type TEXT NOT NULL DEFAULT '',
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    attachable_type TEXT,
    attachable_id BIGINT,
    status TEXT NOT NULL DEFAULT 'pending'
      CHECK (status IN ('pending', 'attached', 'orphaned')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_uploaded_images_user_created ON uploaded_images (user_id, created_at DESC);
CREATE INDEX idx_uploaded_images_attachable ON uploaded_images (attachable_type, attachable_id)
  WHERE attachable_type IS NOT NULL;
CREATE INDEX idx_uploaded_images_status_created ON uploaded_images (status, created_at ASC);
```

### 3.2 New Module: `internal/modules/uploads`
Follows `ob_api`'s modular monolith architecture (`handler`, `service`, `store`, `module.go`, `public.go`) and mirrors the proven `learn_api` 2-step flow:

1. **`POST /api/v1/uploads/sign-s3`** *(Auth required)*
   - Request: `{ "folder": "review_images", "file_name": "cover.jpg", "content_type": "image/jpeg", "file_size": 140733 }`
   - Validation:
     - `folder` in whitelist: `["review_images"]` (extensible later to `"post_images"`, `"user_avatar"`).
     - `content_type` in whitelist: `["image/jpeg", "image/png", "image/webp", "image/gif"]`.
     - `file_size > 0 && file_size <= 10 * 1024 * 1024` (10 MB max).
   - Generates server-controlled key: `ob/{user_id}/{folder}/{sanitized_base}_{6_char_hex}.{ext}`.
   - Uses `aws-sdk-go-v2/service/s3` `PresignClient.PresignPutObject` against DigitalOcean Spaces endpoint (`expires_in: 300s`, `ContentType`, `ACL: public-read`).
   - Response:
     ```json
     {
       "status": true,
       "data": {
         "s3_key": "ob/42/review_images/photo_a1b2c3.jpg",
         "s3_url": "https://<spaces-public-host>/ob/42/review_images/photo_a1b2c3.jpg",
         "signed_url": "https://<spaces-endpoint>/...",
         "headers": {
           "Content-Type": "image/jpeg",
           "x-amz-acl": "public-read"
         }
       }
     }
     ```

2. **`POST /api/v1/uploads/track-uploaded-url`** *(Auth required)*
   - Request: `{ "s3_key": "...", "s3_url": "...", "file_name": "photo.jpg", "file_size": 140733, "content_type": "image/jpeg", "width": 1200, "height": 800 }`
   - Security validation:
     - `s3_key` MUST start with `fmt.Sprintf("ob/%d/", actor.UserID)` (prevents tracking another user's key).
     - `s3_url` MUST equal `strings.TrimRight(publicHost, "/") + "/" + s3_key` (prevents spoofing arbitrary external URLs).
   - Upserts into `uploaded_images` with `status = 'pending'`.
   - Response: `{ "status": true, "data": { "id": 123, "s3_key": "...", "s3_url": "...", "width": 1200, "height": 800 } }`.

### 3.3 Image Attachment Sync (`contracts.UploadTracker`)
Exposed by `uploads` module to `reviews` service via `internal/contracts/uploads.go`:
- Whenever a review is created or updated with `content_json`, `reviews` extracts all `uploadId` values from `type: "image"` nodes and calls `SyncAttachments(ctx, tx, actor.UserID, "Review", review.ID, uploadIDs)` inside the same DB transaction:
  - Owned images present in `uploadIDs` → `attachable_type = 'Review'`, `attachable_id = review.ID`, `status = 'attached'`.
  - Images previously attached to `('Review', review.ID)` that are no longer in `uploadIDs` → `status = 'orphaned'`.

### 3.4 Environment Configuration (`ob_api`)
All DigitalOcean Spaces credentials and endpoints are loaded strictly from environment variables (no hardcoded credentials or fallback secrets):
- `DO_SPACES_ENDPOINT` (e.g. `https://sgp1.digitaloceanspaces.com`)
- `DO_SPACES_REGION` (e.g. `sgp1`)
- `DO_SPACES_BUCKET`
- `DO_SPACES_ACCESS_KEY`
- `DO_SPACES_SECRET_KEY`
- `DO_SPACES_PUBLIC_HOST` (CDN or bucket public URL, e.g. `https://<bucket>.sgp1.cdn.digitaloceanspaces.com`)

If these env vars are unset in local dev without S3 configured, `sign-s3` fails cleanly with `503 Service Unavailable` and a clear config message rather than panicking at startup.

---

## 4. Medium-Style Editor UI/UX & Rendering (`ob_web`)

### 4.1 Component Architecture
Split into clean, isolated units:
- **`src/components/rich-editor/MediumEditor.tsx`** — Reusable Tiptap editor component (props: `initialContentJson`, `initialHtmlFallback`, `onChange({ json, html, text })`, `onUploadImage(file)`, `placeholder`, `disabled`).
  - Extensions: `StarterKit` (configured to allow only `paragraph`, `heading` levels 2–3, `blockquote`, `bulletList`, `orderedList`, `listItem`, `horizontalRule`, `bold`, `italic`, `hardBreak`, `history`), `Link`, `Placeholder`, custom `FigureImage` node (renders `<figure><img /><figcaption /></figure>` with `src`, `alt`, `caption`, `width`, `height`, `uploadId`, and uploading overlay state).
  - **`EditorBubbleMenu.tsx`**: Floating dark toolbar on text selection (`Bold`, `Italic`, `Link` with inline URL input, `H2`, `H3`, `Blockquote`).
  - **`EditorPlusMenu.tsx`**: Circular `+` button on empty lines expanding inline to insert `Image`, `Bullet List`, `Ordered List`, `Divider`.
- **`src/app/_domains/reviews/apis/uploadsApi.ts`** — Client helper `uploadReviewImage(file: File)`:
  1. Validates file type & size (<= 10MB) client-side and reads natural `width`/`height` via `createImageBitmap` / `Image`.
  2. Calls `POST /uploads/sign-s3`.
  3. Performs `fetch(signed_url, { method: "PUT", headers, body: file })` directly to DigitalOcean Spaces.
  4. Calls `POST /uploads/track-uploaded-url` and returns `{ uploadId, src, width, height }`.
- **`src/app/_domains/reviews/hooks/useReviewAutosave.ts`** — Encapsulates draft auto-save state machine (`idle` | `saving` | `saved` | `error` | `unsaved_published`).
- **`src/app/(frontend)/_components/ReviewBookPage/ReviewBookPage.tsx`** — Editorial page shell:
  - Sticky minimal top bar: back link, save status indicator, `Lưu nháp` (when draft), primary green `#1A8917` button `Đăng bài` (draft) / `Cập nhật` (published).
  - Compact warm-paper (`#F7F4ED`) book header strip with cover thumbnail, book title, and interactive 1–5 star rating.
  - Borderless auto-expanding serif title textarea (`Enter` moves focus into `MediumEditor`) + `MediumEditor` canvas (`max-w-[720px]`).

### 4.2 Load, Auto-Save & Publish State Machine
1. **Authentication gate**: If unauthenticated, show a clean prompt to sign in (triggers `openLoginModal`) before editing.
2. **Initial load**: Calls `GET /books/:slug/my-review`.
   - Existing `draft` or `published` review → hydrate title, `voteStar`, and editor (`content_json` if present, else `safe_content_html` fallback).
   - None → start fresh unsaved draft (also check `localStorage` backup key `review-draft:{slug}` if network previously dropped).
3. **Auto-save behavior**:
   - **When new or `status === 'draft'`**: Debounce 2.5s after any title/content/star change → call `POST /reviews` (with `status: 'draft'`) on first save to obtain `review.id`, then `PATCH /reviews/:id` (with `status: 'draft'`) on subsequent saves. Mirror latest JSON to `localStorage` as offline safety net; clear `localStorage` after server save succeeds.
   - **When `status === 'published'`**: Do **not** auto-save over live published content. Mark state as `unsaved_published` ("Có thay đổi chưa lưu") and register `beforeunload` warning until the user clicks **Cập nhật**.
4. **Publish behavior**:
   - Validate non-empty content and `voteStar >= 1` (show inline toast if missing).
   - Wait if any image upload is still in progress (disable submit while uploading).
   - Call `POST /reviews` or `PATCH /reviews/:id` with `status: 'published'`.
   - Invalidate React Query caches (`book`, `book-reviews`, `feeds`, `my-review`) and redirect to `/reviews/${saved.id}` so the user immediately sees their published article.

### 4.3 Reading & Rendering (`ReviewDetailPage` & `SafeReviewContent`)
- Update `SafeReviewContent.tsx` DOMPurify `ALLOWED_TAGS` to add `h2`, `h3`, `hr`, `figure`, `figcaption` and `ALLOWED_ATTR` to add `width`, `height`.
- Add clean editorial prose styles in `src/app/globals.css` (`.editorial-prose h2`, `h3`, `blockquote`, `ul`, `ol`, `hr`, `figure`, `figcaption`, `img`) matching the Medium warm editorial aesthetic.
- `ReviewDetailPage` continues rendering `safe_content_html` for fast SSR and full backward compatibility with legacy reviews.

---

## 5. Error Handling & Edge Cases

- **Image upload failure (network/CORS/DO Spaces error):** Remove temporary placeholder or show inline error state with Retry / Remove actions; display `sonner` toast.
- **Auto-save network failure:** Keep content in editor and `localStorage`, show `Lưu thất bại · Thử lại` button in top bar, retry on next edit or manual click.
- **Concurrent tab / duplicate draft creation:** Unique index `uq_reviews_user_book_origin_active` prevents duplicate rows; if `POST /reviews` returns `409 Conflict`, client refetches `GET /books/:slug/my-review` to recover the existing ID.
- **DO Spaces CORS requirement:** Bucket CORS policy on DigitalOcean Spaces must allow `PUT` from the web frontend origin(s) with headers `Content-Type` and `x-amz-acl`. Documented in deployment notes.
- **XSS prevention:** Both `ob_api` (`bluemonday` UGC editorial policy) and `ob_web` (`DOMPurify`) sanitize `content_html`; `content_json` validator rejects non-`http(s)` link protocols (`javascript:`, `data:`).

---

## 6. Testing Strategy

### Backend (`ob_api`)
- **Unit tests (`internal/modules/reviews`):**
  - `content_json` validator accepts valid Medium schema nodes and rejects unknown node types or `javascript:` links.
  - Plain-text extraction from `content_json`.
  - Draft creation allows empty title / 0 stars; publishing requires non-empty content and `vote_star` 1–5.
  - Drafts are excluded from public feeds, book reviews, and rating stats; only the owner can fetch their own draft via `GET /reviews/:id` or `GET /books/:slug/my-review`.
- **Unit tests (`internal/modules/uploads`):**
  - `sign-s3` rejects disallowed folders, invalid MIME types, and files > 10MB.
  - `track-uploaded-url` rejects keys not prefixed with `ob/{actor.UserID}/` and mismatched `s3_url` hosts.
  - `SyncAttachments` transitions images between `pending` → `attached` → `orphaned`.

### Frontend (`ob_web`)
- **Vitest unit tests:**
  - `uploadsApi`: verifies 3-step `sign-s3` → `PUT` → `track-uploaded-url` sequence and client-side file validation.
  - `useReviewAutosave`: verifies 2.5s debounce for drafts, no auto-save overwrite for published reviews, and retry on failure.
  - `ReviewBookPage`: verifies loading existing draft/published review via `my-review`, publish validation (requires content + star), and legacy HTML fallback.
  - `SafeReviewContent`: verifies `h2`, `h3`, `blockquote`, `figure`, `figcaption`, `hr`, `img` render safely while `<script>` / `onerror` are stripped.
