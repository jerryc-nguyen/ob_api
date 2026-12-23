# Medium-Style Book Review Editor Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Upgrade the `/books/[slug]/review` flow into a Medium-style rich-text editor backed by portable canonical JSON (`content_json`), server-side drafts (`draft` / `published`), and 2-step DigitalOcean Spaces image uploads (`sign-s3` + `track-uploaded-url`) across `ob_api` and `ob_web`.

**Architecture:** `ob_api` adds a new `internal/modules/uploads` module (S3 presigner + `uploaded_images` asset tracking + `contracts.UploadTracker`) and extends `internal/modules/reviews` with `content_json` validation, `draft`/`published` lifecycle, and `GET /api/v1/books/:slug/my-review`. `ob_web` adds a reusable headless Tiptap editor (`src/components/rich-editor/MediumEditor.tsx`), a 3-step DO Spaces upload client, a debounced draft auto-save hook, and updated editorial HTML sanitization/styling.

**Tech Stack:** Go 1.27, Gin, pgx/v5, sqlc, River, `aws-sdk-go-v2/service/s3`, `bluemonday` (`ob_api`); Next.js 16, React 19, Tailwind CSS v4, Tiptap (`@tiptap/react`), DOMPurify, Vitest (`ob_web`).

**Spec:** [2026-12-23-medium-review-editor-design.md](file:///Users/nhan/learning/ob_v2/ob_api/docs/superpowers/specs/2026-12-23-medium-review-editor-design.md)

## Global Constraints

- Book reviews only (no standalone blog posts or topics in v1); editor and uploads module must stay domain-agnostic for future reuse.
- Canonical `content_json` whitelist: blocks `doc`, `paragraph`, `heading` (`level: 2 | 3`), `blockquote`, `bulletList`, `orderedList`, `listItem`, `horizontalRule`, `image` (`src`, `alt`, `caption`, `width`, `height`, `uploadId`), `hardBreak`; marks `bold`, `italic`, `link` (`href` restricted to `http://` or `https://`).
- Upload constraints: `folder` whitelist `["review_images"]`, `content_type` whitelist `["image/jpeg", "image/png", "image/webp", "image/gif"]`, max file size `10 * 1024 * 1024` bytes (10 MB), presign expiry `300s`, key format `ob/{user_id}/{folder}/{sanitized_base}_{6_char_hex}.{ext}`.
- Never hardcode or provide fallback values for `DO_SPACES_*` environment variables; fail cleanly with `503 Service Unavailable` when unconfigured.
- Public queries (`ListFeeds`, `ListBookReviews`, `GetBookRatingStats`, public profile reviews) MUST filter `status = 'published' AND deleted_at IS NULL`.
- Never run `git push` autonomously; commit each completed task cleanly.

## Review Focus

1. Unauthenticated or non-owner calling `GET /api/v1/reviews/:id` on a `draft` review must receive `404 Not Found` (owner receives `200 OK`) — tested in Task 4.
2. Malicious link protocol (`javascript:alert(1)`) or unknown node type (`script`) inside `content_json` must be rejected with `422 Validation` — tested in Task 2.
3. Cross-user `s3_key` spoofing or mismatched `s3_url` host in `POST /api/v1/uploads/track-uploaded-url` must be rejected — tested in Task 3.
4. Editing an already-`published` review must NOT auto-save draft changes over the live published article while typing; only persists on explicit `Cập nhật` — tested in Task 7.
5. Legacy review with `content_json: null` opened in `ReviewBookPage` must hydrate from `safe_content_html` without crashing or wiping content — tested in Task 7.

---

### Task 1: Database Migrations, DO Spaces Config & `sqlc` Codegen (`ob_api`)

**Files:**
- Create: `ob_api/migrations/00011_add_review_drafts_and_content_json.sql`
- Create: `ob_api/migrations/00012_create_uploaded_images_table.sql`
- Create: `ob_api/internal/modules/uploads/store/queries/uploaded_images.sql`
- Modify: `ob_api/internal/modules/reviews/store/queries/reviews.sql`
- Modify: `ob_api/sqlc.yaml`
- Modify: `ob_api/internal/config/config.go`
- Modify: `ob_api/.env.example`
- Test: `ob_api/internal/config/config_test.go`

**Interfaces:**
- Consumes: Existing `reviews` schema (`00005_create_reviews_comments_votes.sql`).
- Produces:
  - `config.Config` fields: `DOSpacesEndpoint`, `DOSpacesRegion`, `DOSpacesBucket`, `DOSpacesAccessKey`, `DOSpacesSecretKey`, `DOSpacesPublicHost` (all `string`, optional at boot, zero hardcoded fallbacks) + `HasDOSpaces() bool`.
  - Generated `reviews/store/gen` queries: `ListReviewsLatest`, `ListReviewsMostFavorited`, `CountReviews`, `GetBookRatingStats` (all filtering `status = 'published'`), `GetMyOriginReviewByBook(ctx, {UserID, BookID})`, updated `CreateReview` & `UpdateReview` (with `ContentJson`, `Status`, `PublishedAt`).
  - Generated `uploads/store/gen` queries: `UpsertUploadedImage`, `ListAttachedUploadIDs`, `AttachUploadedImages`, `MarkOrphanedUploadedImages`.

- [ ] **Step 1: Write failing config test for `DO_SPACES_*` env loading**

Add test in `ob_api/internal/config/config_test.go`:
```go
func TestLoadDOSpacesConfig(t *testing.T) {
	// Verify DO_SPACES_* env vars populate Config and HasDOSpaces() returns true only when all 6 are set;
	// verify empty env leaves all 6 fields "" and HasDOSpaces() == false (no hardcoded defaults).
}
```

- [ ] **Step 2: Run config test to verify it fails**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/config/... -run TestLoadDOSpacesConfig`
Expected: FAIL with undefined `HasDOSpaces` / `DOSpacesEndpoint`.

- [ ] **Step 3: Implement `DO_SPACES_*` config fields and `.env.example` entries**

In `ob_api/internal/config/config.go`, add `DO_SPACES_ENDPOINT`, `DO_SPACES_REGION`, `DO_SPACES_BUCKET`, `DO_SPACES_ACCESS_KEY`, `DO_SPACES_SECRET_KEY`, `DO_SPACES_PUBLIC_HOST` to `envSecrets` and `Config`, plus `func (c Config) HasDOSpaces() bool`. Add empty key placeholders (no secret values) to `ob_api/.env.example`.

- [ ] **Step 4: Run config test to verify it passes**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/config/...`
Expected: PASS.

- [ ] **Step 5: Write Goose migrations `00011` and `00012`**

Create `00011_add_review_drafts_and_content_json.sql` (adds `content_json JSONB`, `status TEXT NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'published'))`, `published_at TIMESTAMPTZ`, backfills `published_at = created_at`, creates `uq_reviews_user_book_origin_active`, `idx_reviews_published_created`, `idx_reviews_book_published`, plus `-- +goose Down`) and `00012_create_uploaded_images_table.sql` (exact schema from Spec Section 3.1, plus `-- +goose Down`).

- [ ] **Step 6: Update `reviews.sql`, add `uploaded_images.sql`, update `sqlc.yaml`, and generate code**

- In `ob_api/internal/modules/reviews/store/queries/reviews.sql`:
  - Add `AND status = 'published'` to `ListReviewsLatest`, `ListReviewsMostFavorited`, `CountReviews`, `GetBookRatingStats`. Order `ListReviewsLatest` by `COALESCE(published_at, created_at) DESC, id DESC`.
  - Add `GetMyOriginReviewByBook :one` (`WHERE user_id = $1 AND book_id = $2 AND confirmed_origin = true AND deleted_at IS NULL LIMIT 1`).
  - Update `CreateReview` to accept `content_json`, `status`, `published_at`.
  - Update `UpdateReview` to accept nullable `content_json`, `status`, `published_at`.
- Create `ob_api/internal/modules/uploads/store/queries/uploaded_images.sql` with `UpsertUploadedImage :one`, `AttachUploadedImages :exec` (`WHERE user_id = $1 AND id = ANY($4::bigint[])`), and `MarkOrphanedUploadedImages :exec` (`WHERE user_id = $1 AND attachable_type = $2 AND attachable_id = $3 AND NOT (id = ANY($4::bigint[]))`).
- Add `uploads` entry to `ob_api/sqlc.yaml` and run:
  `cd /Users/nhan/learning/ob_v2/ob_api && make sqlc`
  Expected: exits 0 with updated `gen/` files.

- [ ] **Step 7: Commit Task 1**

```bash
cd /Users/nhan/learning/ob_v2/ob_api && git add migrations/00011_* migrations/00012_* sqlc.yaml .env.example internal/config/ internal/modules/reviews/store/ internal/modules/uploads/store/ && git commit -m "feat(db): add review drafts, content_json, uploaded_images schema and sqlc queries"
```

---

### Task 2: Canonical `content_json` Validator, Plain-Text Extractor & Editorial Sanitizer (`ob_api`)

**Files:**
- Create: `ob_api/internal/modules/reviews/contentdoc/doc.go`
- Create: `ob_api/internal/modules/reviews/contentdoc/doc_test.go`
- Modify: `ob_api/internal/platform/sanitizer/sanitizer.go`
- Modify: `ob_api/internal/platform/sanitizer/sanitizer_test.go`

**Interfaces:**
- Consumes: Standard library `encoding/json`, `net/url`, `strings`; `bluemonday`.
- Produces:
  - `contentdoc.ParsedDoc{ PlainText string; UploadIDs []int64; HasContent bool }`
  - `contentdoc.ValidateAndParse(raw json.RawMessage) (ParsedDoc, error)`
  - `sanitizer.Sanitizer.CleanUGC(raw string) string` allowing `h2`, `h3`, `hr`, `figure`, `figcaption`, `img[src,alt,width,height]`, `a[href,target,rel]`, `p`, `br`, `strong`, `em`, `b`, `i`, `blockquote`, `ul`, `ol`, `li`.

- [ ] **Step 1: Write failing tests for `contentdoc.ValidateAndParse` and editorial `CleanUGC`**

In `ob_api/internal/modules/reviews/contentdoc/doc_test.go`:
- `TestValidateAndParse_ValidMediumDoc`: doc with `heading (level 2)`, `paragraph` with `bold` + `https://` `link`, `blockquote`, `bulletList`, `horizontalRule`, `image` with `uploadId: 12` and `caption` → returns `HasContent == true`, `UploadIDs == []int64{12}`, expected `PlainText`.
- `TestValidateAndParse_RejectsUnknownNode`: node `type: "script"` → returns error.
- `TestValidateAndParse_RejectsUnsafeLinkProtocol`: link `href: "javascript:alert(1)"` → returns error.
- `TestValidateAndParse_RejectsInvalidHeadingLevel`: heading `level: 1` → returns error.
- `TestValidateAndParse_EmptyDoc`: `{"type":"doc","content":[{"type":"paragraph"}]}` → `HasContent == false`, no error.

In `ob_api/internal/platform/sanitizer/sanitizer_test.go`:
- `TestCleanUGC_AllowsMediumEditorialTagsAndStripsXSS`: keeps `<h2>`, `<h3>`, `<hr>`, `<figure><img src="https://cdn.example/a.jpg" width="800" height="600"><figcaption>Cap</figcaption></figure>`, strips `<script>` and `onerror`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/modules/reviews/contentdoc/... ./internal/platform/sanitizer/...`
Expected: FAIL.

- [ ] **Step 3: Implement `contentdoc.ValidateAndParse` and update `sanitizer.New()`**

- Implement recursive validator + text/uploadId extractor in `ob_api/internal/modules/reviews/contentdoc/doc.go` enforcing the exact Global Constraints whitelist.
- Update `ob_api/internal/platform/sanitizer/sanitizer.go` so `ugc` permits `figure`, `figcaption`, `h2`, `h3`, `hr`, and `width`/`height` on `img`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/modules/reviews/contentdoc/... ./internal/platform/sanitizer/...`
Expected: PASS.

- [ ] **Step 5: Commit Task 2**

```bash
cd /Users/nhan/learning/ob_v2/ob_api && git add internal/modules/reviews/contentdoc/ internal/platform/sanitizer/ && git commit -m "feat(reviews): add canonical content_json validator and editorial HTML sanitizer"
```

---

### Task 3: `internal/modules/uploads` Module — DO Spaces Presign, Track & Attachment Sync (`ob_api`)

**Files:**
- Modify: `ob_api/go.mod` / `ob_api/go.sum` (add `aws-sdk-go-v2/credentials`, `aws-sdk-go-v2/service/s3`)
- Create: `ob_api/internal/contracts/uploads.go`
- Create: `ob_api/internal/modules/uploads/s3_signer.go`
- Create: `ob_api/internal/modules/uploads/service/service.go`
- Create: `ob_api/internal/modules/uploads/service/service_test.go`
- Create: `ob_api/internal/modules/uploads/handler/handler.go`
- Create: `ob_api/internal/modules/uploads/handler/routes.go`
- Create: `ob_api/internal/modules/uploads/module.go`
- Create: `ob_api/internal/modules/uploads/public.go`
- Modify: `ob_api/internal/app/api.go`

**Interfaces:**
- Consumes: `uploads/store/gen.Querier`, `config.Config`, `contracts.ActorFromContext`, `contracts.TokenVerifier`.
- Produces:
  - `contracts.UploadTracker`: `SyncAttachments(ctx context.Context, tx pgx.Tx, userID int64, attachableType string, attachableID int64, uploadIDs []int64) error`
  - HTTP routes: `POST /api/v1/uploads/sign-s3`, `POST /api/v1/uploads/track-uploaded-url` (both `middleware.RequireAuth`).
  - `uploads.New(deps) *Module`, `Module.RegisterRoutes(v1, verifier)`, `Module.PublicTracker() contracts.UploadTracker`.

- [ ] **Step 1: Add AWS SDK v2 S3 packages**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go get github.com/aws/aws-sdk-go-v2/aws github.com/aws/aws-sdk-go-v2/credentials github.com/aws/aws-sdk-go-v2/service/s3`

- [ ] **Step 2: Write failing unit tests in `internal/modules/uploads/service/service_test.go`**

Test cases using a fake `Presigner` interface and fake `gen.Querier`:
- `TestSignS3_ValidRequest`: returns `s3_key` matching `^ob/42/review_images/.+_[0-9a-f]{6}\.jpg$`, `s3_url` with `publicHost`, `signed_url`, and headers `Content-Type` + `x-amz-acl: public-read`.
- `TestSignS3_RejectsInvalidFolderMimeOrSize`: rejects unknown folder, `application/pdf`, `file_size > 10MB`, or `file_size <= 0` with `apperr.Validation`.
- `TestSignS3_UnconfiguredReturnsUnavailable`: nil presigner returns `503 Service Unavailable`.
- `TestTrackUploadedURL_RejectsCrossUserKeyAndHostMismatch`: rejects `s3_key` not prefixed with `ob/{actor.UserID}/` and `s3_url` not matching `publicHost + "/" + s3_key`.
- `TestSyncAttachments_AttachesAndMarksOrphans`: calls `AttachUploadedImages` and `MarkOrphanedUploadedImages` with deduplicated `uploadIDs`.

- [ ] **Step 3: Run tests to verify they fail**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/modules/uploads/...`
Expected: FAIL.

- [ ] **Step 4: Implement `contracts/uploads.go`, `s3_signer.go`, `uploads/service`, `uploads/handler`, `uploads/module.go`, and wire into `internal/app/api.go`**

- Define `Presigner` interface in `uploads/service` so unit tests mock S3 signing cleanly while `s3_signer.go` implements it with `s3.NewPresignClient` targeting `cfg.DOSpacesEndpoint` + `cfg.DOSpacesRegion`.
- Wire `uploadsMod := uploads.New(...)`, register routes on `v1`, and pass `UploadTracker: uploadsMod.PublicTracker()` into `reviews.Deps` (wired in Task 4).

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/modules/uploads/...`
Expected: PASS.

- [ ] **Step 6: Commit Task 3**

```bash
cd /Users/nhan/learning/ob_v2/ob_api && git add go.mod go.sum internal/contracts/uploads.go internal/modules/uploads/ internal/app/api.go && git commit -m "feat(uploads): add DO Spaces presign, track-uploaded-url, and attachment sync module"
```

---

### Task 4: Review Drafts, `content_json`, `my-review` Endpoint & Attachment Sync (`ob_api`)

**Files:**
- Modify: `ob_api/internal/modules/reviews/module.go`
- Modify: `ob_api/internal/modules/reviews/service/service.go`
- Modify: `ob_api/internal/modules/reviews/service/upsert_review.go`
- Modify: `ob_api/internal/modules/reviews/service/get_review.go`
- Modify: `ob_api/internal/modules/reviews/service/service_test.go`
- Modify: `ob_api/internal/modules/reviews/handler/dto.go`
- Modify: `ob_api/internal/modules/reviews/handler/review_handler.go`
- Modify: `ob_api/internal/modules/reviews/handler/routes.go`
- Modify: `ob_api/internal/modules/reviews/handler/review_handler_test.go`

**Interfaces:**
- Consumes: `contentdoc.ValidateAndParse`, `contracts.UploadTracker`, updated `reviews/store/gen.Querier`.
- Produces:
  - `GET /api/v1/books/:slug/my-review` (Auth required; returns `ReviewDTO` or `null`).
  - `GET /api/v1/reviews/:id` (uses `middleware.OptionalAuth(verifier)` so owners can read their own `draft`, non-owners get `404`).
  - `POST /api/v1/reviews` & `PATCH /api/v1/reviews/:id` accepting `content_json`, `content_html`, `status` (`draft` | `published`), returning `status`, `published_at`, `content_json` in `ReviewDTO`.

- [ ] **Step 1: Write failing service & handler tests**

In `ob_api/internal/modules/reviews/service/service_test.go`:
- `TestCreateReview_DraftAllowsEmptyTitleAndZeroStars_NoRatingJob`: creating `status: "draft"` with `vote_star: 0` succeeds and does NOT enqueue `ReviewRatingChangedArgs`.
- `TestCreateReview_PublishedRequiresContentAndStar`: `status: "published"` with `vote_star: 0` or empty content returns `apperr.Validation`.
- `TestCreateReview_DuplicateActiveOriginReturnsConflict`: unique violation maps to `409 Conflict`.
- `TestUpdateReview_DraftToPublishedSetsPublishedAtAndEnqueuesRatingAndSyncsUploads`: transitioning `draft -> published` sets `published_at`, enqueues `ReviewRatingChangedArgs`, and calls `UploadTracker.SyncAttachments` with extracted `uploadIds`.
- `TestGetReview_DraftVisibleOnlyToOwner`: unauthenticated or different user gets `apperr.NotFound`; owner gets `200`.
- `TestGetMyReviewByBookSlug`: returns owner's draft or published review, or `nil` if none.

- [ ] **Step 2: Run review tests to verify they fail**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race ./internal/modules/reviews/...`
Expected: FAIL.

- [ ] **Step 3: Implement service, handler, DTO, and route updates**

- Add `UploadTracker contracts.UploadTracker` to `reviews.Deps` and `service.Service` (wire in `internal/app/api.go`).
- Update `CreateReview` & `UpdateReview`: parse/validate `ContentJSON` via `contentdoc.ValidateAndParse`, enforce `draft` vs `published` validation rules, map pg unique violation `uq_reviews_user_book_origin_active` to `apperr.Conflict`, conditionally enqueue rating job, and call `SyncAttachments` inside `WithTx`.
- Update `GetReview` to enforce draft ownership check; add `GetMyReviewByBookSlug`.
- Update `handler/dto.go`, `handler/review_handler.go`, and `handler/routes.go` (`OptionalAuth` on `GET /reviews/:id`, `RequireAuth` on `GET /books/:slug/my-review`).

- [ ] **Step 4: Run all `ob_api` unit tests**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race -count=1 ./...`
Expected: PASS (all packages green).

- [ ] **Step 5: Commit Task 4**

```bash
cd /Users/nhan/learning/ob_v2/ob_api && git add internal/modules/reviews/ internal/app/api.go && git commit -m "feat(reviews): support drafts, content_json, my-review endpoint, and upload attachment sync"
```

---

### Task 5: Frontend Types, Review API & 3-Step DO Spaces Upload Client (`ob_web`)

**Files:**
- Modify: `ob_web/src/app/_domains/reviews/types/index.ts`
- Modify: `ob_web/src/app/_domains/reviews/apis/index.ts`
- Create: `ob_web/src/app/_domains/reviews/apis/uploadsApi.ts`
- Create: `ob_web/src/app/_domains/reviews/hooks/useMyBookReview.ts`
- Modify: `ob_web/src/app/_domains/reviews/index.ts`
- Test: `ob_web/src/app/_domains/reviews/__tests__/uploadsApi.test.ts`

**Interfaces:**
- Consumes: `ob_api` endpoints `/uploads/sign-s3`, `/uploads/track-uploaded-url`, `/books/:slug/my-review`, `/reviews`, `/reviews/:id`.
- Produces:
  - `ReviewStatus = "draft" | "published"`, `ReviewContentJSON = Record<string, unknown>` on `ReviewItem`.
  - `reviewsApi.getMyBookReview(bookSlug: string)`, updated `createReview` / `updateReview` payloads (`content_json?`, `content_html?`, `status?`).
  - `uploadsApi.uploadReviewImage(file: File): Promise<{ uploadId: number; src: string; width: number; height: number }>`.
  - `useMyBookReview(bookSlug: string, enabled: boolean)`.

- [ ] **Step 1: Write failing Vitest test for `uploadsApi.uploadReviewImage`**

In `ob_web/src/app/_domains/reviews/__tests__/uploadsApi.test.ts`:
- Verifies client-side rejection of invalid MIME (`application/pdf`) and files `> 10MB` before calling `sign-s3`.
- Mocks `axiosClient.post` and global `fetch`: verifies exact 3-step sequence `POST /uploads/sign-s3` → `PUT signed_url` with returned headers → `POST /uploads/track-uploaded-url` with `width`/`height`, returning `{ uploadId, src, width, height }`.
- Verifies error propagation when DO Spaces `PUT` returns non-2xx.

- [ ] **Step 2: Run Vitest to verify it fails**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/app/_domains/reviews/__tests__/uploadsApi.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement types, `reviewsApi` updates, `uploadsApi.ts`, and `useMyBookReview.ts`**

Implement cleanly and export from `src/app/_domains/reviews/index.ts`.

- [ ] **Step 4: Run Vitest to verify it passes**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/app/_domains/reviews/__tests__/uploadsApi.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit Task 5**

```bash
cd /Users/nhan/learning/ob_v2/ob_web && git add src/app/_domains/reviews/ && git commit -m "feat(reviews): add draft/content_json types, my-review hook, and DO Spaces upload client"
```

---

### Task 6: Reusable Medium-Style Tiptap Editor (`ob_web`)

**Files:**
- Modify: `ob_web/package.json` / `ob_web/package-lock.json` (install `@tiptap/react`, `@tiptap/pm`, `@tiptap/starter-kit`, `@tiptap/extension-link`, `@tiptap/extension-placeholder`)
- Create: `ob_web/src/components/rich-editor/extensions/FigureImage.tsx`
- Create: `ob_web/src/components/rich-editor/EditorBubbleMenu.tsx`
- Create: `ob_web/src/components/rich-editor/EditorPlusMenu.tsx`
- Create: `ob_web/src/components/rich-editor/MediumEditor.tsx`
- Create: `ob_web/src/components/rich-editor/index.ts`
- Test: `ob_web/src/components/rich-editor/__tests__/MediumEditor.test.tsx`

**Interfaces:**
- Consumes: `onUploadImage(file: File): Promise<{ uploadId: number; src: string; width: number; height: number }>`.
- Produces:
  - `MediumEditorHandle` ref (`focus(): void`)
  - `MediumEditorProps`: `{ initialContentJson?: Record<string, unknown> | null; initialHtmlFallback?: string | null; onChange: (doc: { json: Record<string, unknown>; html: string; text: string }) => void; onUploadImage: (file: File) => Promise<{ uploadId: number; src: string; width: number; height: number }>; onUploadingChange?: (uploading: boolean) => void; placeholder?: string; disabled?: boolean }`.

- [ ] **Step 1: Install Tiptap packages**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm install @tiptap/react @tiptap/pm @tiptap/starter-kit @tiptap/extension-link @tiptap/extension-placeholder`

- [ ] **Step 2: Write failing tests in `src/components/rich-editor/__tests__/MediumEditor.test.tsx`**

- Renders initial content from `initialContentJson` and emits `{ json, html, text }` on change.
- Falls back to `initialHtmlFallback` when `initialContentJson` is `null` (legacy review compatibility).
- `FigureImage` renders `<figure>` with `<img>` and editable `<figcaption>` and exposes `uploadId`, `width`, `height` in serialized JSON.

- [ ] **Step 3: Run test to verify it fails**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/components/rich-editor/__tests__/MediumEditor.test.tsx`
Expected: FAIL.

- [ ] **Step 4: Implement `FigureImage`, `EditorBubbleMenu`, `EditorPlusMenu`, and `MediumEditor`**

- Configure `StarterKit` to disable unused nodes (`codeBlock`, `code`, `strike`, headings other than `[2, 3]`) matching Global Constraints.
- `FigureImage` custom Tiptap node (`name: "image"`, `group: "block"`, `atom: true`) with React NodeView supporting `uploading`, `error` (Retry / Remove), and inline caption editing; serializes to `<figure><img ... /><figcaption>...</figcaption></figure>`.
- Support image insertion via `+` menu, drag-and-drop, and clipboard paste; track active uploads via `onUploadingChange`.

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/components/rich-editor/__tests__/MediumEditor.test.tsx`
Expected: PASS.

- [ ] **Step 6: Commit Task 6**

```bash
cd /Users/nhan/learning/ob_v2/ob_web && git add package.json package-lock.json src/components/rich-editor/ && git commit -m "feat(editor): add reusable Medium-style Tiptap editor with inline FigureImage"
```

---

### Task 7: `useReviewAutosave` Hook & Upgraded `ReviewBookPage` (`ob_web`)

**Files:**
- Create: `ob_web/src/app/_domains/reviews/hooks/useReviewAutosave.ts`
- Modify: `ob_web/src/app/_domains/reviews/index.ts`
- Modify: `ob_web/src/app/(frontend)/_components/ReviewBookPage/ReviewBookPage.tsx`
- Create: `ob_web/src/app/_domains/reviews/__tests__/useReviewAutosave.test.ts`
- Modify: `ob_web/src/app/(frontend)/_components/ReviewBookPage/__tests__/ReviewBookPage.test.tsx`

**Interfaces:**
- Consumes: `reviewsApi`, `uploadsApi.uploadReviewImage`, `useMyBookReview`, `MediumEditor`.
- Produces:
  - `useReviewAutosave({ bookSlug, reviewId, status, draftPayload, enabled })` returning `{ saveState, lastSavedAt, resolvedReviewId, saveDraftNow, markDirty, clearLocalBackup }`.
  - Upgraded `/books/[slug]/review` page (`ReviewBookPage`).

- [ ] **Step 1: Write failing tests for `useReviewAutosave` and `ReviewBookPage`**

In `useReviewAutosave.test.ts`:
- Debounces 2.5s and calls `POST /reviews` (`status: "draft"`) on first save, then `PATCH /reviews/:id` (`status: "draft"`) on subsequent edits.
- When `status === "published"`, edits set `saveState === "unsaved_published"` and **never** auto-call `PATCH /reviews/:id`.
- On `409 Conflict` from `POST /reviews`, refetches `getMyBookReview` to recover `reviewId`.
- On network failure, keeps `localStorage` backup and sets `saveState === "error"`.

In `ReviewBookPage.test.tsx`:
- Hydrates existing `draft` from `useMyBookReview` and legacy review (`content_json: null`) from `safe_content_html`.
- Blocks publishing if content is empty or `voteStar < 1` (shows toast).
- Publishes with `status: "published"`, invalidates queries, and redirects to `/reviews/${saved.id}`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/app/_domains/reviews/__tests__/useReviewAutosave.test.ts src/app/\(frontend\)/_components/ReviewBookPage/__tests__/ReviewBookPage.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement `useReviewAutosave` and upgrade `ReviewBookPage.tsx`**

- Sticky top bar with save status indicator, `Lưu nháp` (for drafts), primary `#1A8917` button `Đăng bài` / `Cập nhật` (disabled while image upload is active).
- Auth gate prompting login if unauthenticated.
- Compact warm-paper book context + interactive 1–5 star rating strip.
- Auto-expanding borderless serif title (`Enter` focuses `MediumEditor`) + `MediumEditor`.
- `beforeunload` warning when `saveState` is `saving`, `error`, or `unsaved_published`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/app/_domains/reviews/__tests__/useReviewAutosave.test.ts src/app/\(frontend\)/_components/ReviewBookPage/__tests__/ReviewBookPage.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit Task 7**

```bash
cd /Users/nhan/learning/ob_v2/ob_web && git add src/app/_domains/reviews/ src/app/\(frontend\)/_components/ReviewBookPage/ && git commit -m "feat(reviews): upgrade ReviewBookPage with MediumEditor and server-side draft autosave"
```

---

### Task 8: Editorial Prose Rendering (`SafeReviewContent` & `globals.css`) + Full Verification (`ob_web` & `ob_api`)

**Files:**
- Modify: `ob_web/src/app/_domains/reviews/components/SafeReviewContent.tsx`
- Modify: `ob_web/src/app/globals.css`
- Test: `ob_web/src/app/_domains/reviews/__tests__/SafeReviewContent.test.tsx`

**Interfaces:**
- Consumes: `safe_content_html` from `ob_api`.
- Produces: Safe editorial rendering of `h2`, `h3`, `hr`, `figure`, `figcaption`, `img[width,height]`, `blockquote`, `ul`, `ol`, `li`, `a` across `ReviewDetailPage`.

- [ ] **Step 1: Write failing test in `SafeReviewContent.test.tsx`**

- Renders `<h2>`, `<h3>`, `<hr>`, `<figure><img src="https://cdn.example/a.jpg" width="800" height="600"><figcaption>Caption</figcaption></figure>`, and strips `<script>alert(1)</script>` and `onerror`.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npx vitest run src/app/_domains/reviews/__tests__/SafeReviewContent.test.tsx`
Expected: FAIL (`h2`/`figure`/`figcaption` currently stripped).

- [ ] **Step 3: Update `SafeReviewContent.tsx` and `globals.css`**

- Expand `DOMPurify` `ALLOWED_TAGS` and `ALLOWED_ATTR` in `SafeReviewContent.tsx`.
- Add `.editorial-prose` styles for `h2`, `h3`, `hr`, `figure`, `figcaption`, `img` in `ob_web/src/app/globals.css`.

- [ ] **Step 4: Run full verification across both repos**

Run:
- `cd /Users/nhan/learning/ob_v2/ob_web && npm run typecheck && npm run test && npm run build`
- `cd /Users/nhan/learning/ob_v2/ob_api && go test -race -count=1 ./...`
Expected: All typechecks, unit tests, and production build PASS with 0 errors.

- [ ] **Step 5: Commit Task 8**

```bash
cd /Users/nhan/learning/ob_v2/ob_web && git add src/app/_domains/reviews/components/SafeReviewContent.tsx src/app/_domains/reviews/__tests__/SafeReviewContent.test.tsx src/app/globals.css && git commit -m "feat(reviews): support Medium editorial HTML tags and prose typography"
```
