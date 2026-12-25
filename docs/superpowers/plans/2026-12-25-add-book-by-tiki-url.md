# Add Book by Tiki URL Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Enable users to paste a `tiki.vn` book URL in `AddToLibraryModal.tsx` to automatically fetch, parse (`__NEXT_DATA__`), preview, edit, and save book metadata + images into `ob_api` (`books` & `user_books`).

**Architecture:** `ob_api` adds a standalone `book_parsers` module (`POST /v1/books/parse`) with a `tiki` parser that extracts `props.initialState.productv2.productData.response.data` from `__NEXT_DATA__`, plus a migration extending `books` (`source_key`, `image_urls`, metadata columns) and `user_books` (`user_uploaded_image_urls`) with `SourceKey` -> `ProductKey` deduplication in `AddMyBook`. `ob_web` updates `AddToLibraryModal.tsx` with Tiki URL validation, `onBlur`/`onPaste`/button auto-parsing, a collapsible detail accordion, Tiki gallery preview, and user image upload via `uploadsApi`.

**Tech Stack:** Go 1.23+, Gin, pgx/v5, sqlc, Goose migrations (`ob_api`); Next.js 16, React 19, TypeScript, TanStack Query, Vitest (`ob_web`).

**Spec:** `docs/superpowers/specs/2026-12-25-add-book-by-tiki-url-design.md`

## Global Constraints

- Deduplication lookup order in `AddMyBook` MUST check `SourceKey` first, then `ProductKey` (explicit `ProductKey` or deterministic `generateProductKey(name, author)`).
- Exclude `quantity`, `weight`, `cost_price`, and all lending/selling checkboxes (`lend`, `swap`, `sell`, `price`, `give_away`, `support_come_and_read`).
- Store Tiki CDN URLs directly in `books.image_urls` (`cover_image_url` defaults to `image_urls[0]`); store user-uploaded images (via `uploads` module) in `user_books.user_uploaded_image_urls`.
- `tiki.sku` is Tiki's internal SKU and MUST NOT be mapped to `isbn13`.
- Never commit `.env` or secrets; never run `git push` autonomously.
- Before final handoff, export cURL test documentation to `docs/ideas/add-book-flow/testings/localhost.md`.

## Review Focus

- **Tiki URL variants:** URLs with query params (`?spid=197655115`), `www.tiki.vn` / `m.tiki.vn`, or trailing whitespace must validate and extract the product ID cleanly, while non-Tiki or non-product URLs (e.g. `https://tiki.vn/nha-sach-tiki/c8322`) must be rejected with a validation error.
- **Anti-bot / malformed HTML from Tiki:** Non-200 HTTP responses, timeouts, or HTML missing `<script id="__NEXT_DATA__">` must return a clean error without panicking and without clearing user-typed form fields in `AddToLibraryModal`.
- **Vietnamese diacritics & repeated author in `generateProductKey`:** Titles like `"Sách Người Thông Minh..."` with `"Đ"`/`"đ"` and accented characters must normalize to ASCII slugs (`sach-nguoi-thong-minh...`), and empty author must produce `-wr-by-na`.
- **`SourceKey` backfill race:** When matching an existing catalog book by `ProductKey` whose `source_key` is empty, backfilling `source_key` must not fail the transaction if another row already holds that `source_key`.
- **Submit while parsing or uploading:** `AddToLibraryModal` must disable **Lưu vào thư viện** while `parsing` or `uploading` is active, and allow removing individual uploaded photos before submit.

---

### Task 1: Database Migration & `sqlc` Queries (`ob_api`)

**Files:**
- Create: `migrations/00017_add_book_metadata_and_source_key.sql`
- Modify: `internal/modules/books/store/queries/books.sql`
- Modify: `internal/modules/books/store/queries/user_books.sql`
- Generated: `internal/modules/books/store/gen/*` (via `make sqlc`)

**Interfaces:**
- Produces `gen.Book` and `gen.UserBook` structs with new columns (`SourceKey`, `ImageUrls`, `Publisher`, `Company`, `Translator`, `PageCount`, `Size`, `CoverType`, `PublishedAt`, `UserUploadedImageUrls`), plus `GetBookBySourceKey(ctx, sourceKey string)`, `UpdateBookSourceKeyIfEmpty(ctx, params)`, and updated `CreateBook` / `CreateUserBook` / user-book select queries.

- [ ] **Step 1: Create migration `migrations/00017_add_book_metadata_and_source_key.sql`**

Add `-- +goose Up` altering `books` (`source_key`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`) + `CREATE UNIQUE INDEX idx_books_source_key ON books (source_key) WHERE source_key <> '';` and altering `user_books` (`user_uploaded_image_urls TEXT[] NOT NULL DEFAULT '{}'`), plus `-- +goose Down` dropping those columns and index.

- [ ] **Step 2: Update `internal/modules/books/store/queries/books.sql`**

Add:
- `GetBookBySourceKey :one` (`SELECT * FROM books WHERE source_key = $1 LIMIT 1;`)
- `UpdateBookSourceKeyIfEmpty :exec` (`UPDATE books SET source_key = $2, updated_at = now() WHERE id = $1 AND source_key = '' AND NOT EXISTS (SELECT 1 FROM books b2 WHERE b2.source_key = $2);`)
- Update `CreateBook :one` to include `source_key`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`.

- [ ] **Step 3: Update `internal/modules/books/store/queries/user_books.sql`**

Update:
- `ListActiveUserBooksByUserID :many`, `GetActiveUserBookByID :one`, `GetActiveUserBookByUserAndBook :one` to select `ub.user_uploaded_image_urls` and `b.source_key, b.image_urls, b.publisher, b.company, b.translator, b.page_count, b.size, b.cover_type, b.published_at`.
- `CreateUserBook :one` to include `user_uploaded_image_urls`.

- [ ] **Step 4: Run `sqlc` generation and verify**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && make sqlc`
Expected: Exit code 0 with updated files in `internal/modules/books/store/gen/`.

- [ ] **Step 5: Commit migration and generated store**

```bash
git add migrations/00017_add_book_metadata_and_source_key.sql internal/modules/books/store/
git commit -m "feat(books): add source_key, metadata columns, and user_uploaded_image_urls"
```

---

### Task 2: Deterministic `generateProductKey`, `AddMyBook` Deduplication & DTOs (`ob_api`)

**Files:**
- Modify: `internal/modules/books/service/slug.go`
- Modify: `internal/modules/books/service/service.go`
- Modify: `internal/modules/books/service/add_my_book.go`
- Modify: `internal/modules/books/service/list_books.go`, `list_user_books.go`, `get_book_detail.go`, `update_my_book.go` (populate new `BookItem` fields)
- Modify: `internal/modules/books/service/service_test.go`
- Modify: `internal/modules/books/handler/dto.go`
- Modify: `internal/modules/books/handler/my_book_handler.go`
- Modify: `internal/modules/books/handler/book_handler_test.go`

**Interfaces:**
- Consumes: `gen.Querier` methods from Task 1.
- Produces: `service.generateProductKey(name, author string) string`, `service.AddMyBookInput` (with `SourceKey`, `ImageURLs`, `CoverImageURL`, `Publisher`, `Company`, `Translator`, `PageCount`, `Size`, `CoverType`, `PublishedAt`, `UserUploadedImageURLs`), `handler.AddMyBookRequest`, `handler.BookDTO`.

- [ ] **Step 1: Write failing tests in `internal/modules/books/service/service_test.go`**

Add tests covering:
1. `TestGenerateProductKey`: Vietnamese diacritics (`"Đắc Nhân Tâm"`, `"Dale Carnegie"` -> `"dac-nhan-tam-wr-by-dale-carnegie"`), repeated author in title, and empty author (`-> "...-wr-by-na"`).
2. `TestAddMyBook_DeduplicatesBySourceKeyFirst`: existing book with `source_key = "tiki_197655113"` is matched even if user submits a different `name`/`author`; `user_books` gets `user_uploaded_image_urls` and `custom_*` overrides, `owners_count` increments.
3. `TestAddMyBook_FallsBackToProductKeyAndBackfillsSourceKey`: existing book with matching deterministic `product_key` and empty `source_key` is matched and its `source_key` is backfilled.
4. `TestAddMyBook_DefaultsCoverImageToFirstImageURL`: creating a new book with `image_urls: ["https://cdn/1.jpg", "https://cdn/2.jpg"]` and empty `cover_image_url` sets `cover_image_url = "https://cdn/1.jpg"`.

- [ ] **Step 2: Run service tests to verify failure**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -v ./internal/modules/books/service/...`
Expected: FAIL (missing fields / functions).

- [ ] **Step 3: Implement `generateProductKey` in `slug.go` and update `AddMyBook` + `BookItem` + `memBooksQuerier`**

- In `slug.go`: implement `generateProductKey(name, author string) string` (strip zero-width/invisible chars, map `đ`/`Đ` + Unicode NFD marks to ASCII, strip author from name if present, slugify, `<name_slug>-wr-by-<author_slug_or_na>`) and `randomSuffix4Hex() string` for slug collision fallback.
- In `service.go` and `list_*.go`/`get_book_detail.go`/`update_my_book.go`: add `SourceKey`, `ImageURLs`, `Publisher`, `Company`, `Translator`, `PageCount`, `Size`, `CoverType`, `PublishedAt`, `UserUploadedImageURLs` to `BookItem` and map them in `bookItemFromCatalog` and user-book mappers.
- In `add_my_book.go`: implement `SourceKey` -> `ProductKey` lookup order, `linkExistingCatalogBook` (with `UpdateBookSourceKeyIfEmpty`), and `createNewBook` (defaulting `cover_image_url` to `image_urls[0]`).

- [ ] **Step 4: Update `handler/dto.go`, `handler/my_book_handler.go`, and `handler/book_handler_test.go`**

Wire the new fields in `AddMyBookRequest` and `BookDTO` (including `toBookDTO`), and add a handler test verifying `POST /v1/my_books` accepts and returns `source_key`, `image_urls`, metadata fields, and `user_uploaded_image_urls`.

- [ ] **Step 5: Run tests to verify pass**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race -count=1 ./internal/modules/books/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/books/
git commit -m "feat(books): add SourceKey->ProductKey deduplication and metadata support"
```

---

### Task 3: `book_parsers` Module & Tiki Parser (`ob_api`)

**Files:**
- Create: `internal/modules/book_parsers/tiki/parser.go`
- Create: `internal/modules/book_parsers/tiki/parser_test.go`
- Create: `internal/modules/book_parsers/service/service.go`
- Create: `internal/modules/book_parsers/service/service_test.go`
- Create: `internal/modules/book_parsers/handler/dto.go`
- Create: `internal/modules/book_parsers/handler/handler.go`
- Create: `internal/modules/book_parsers/handler/routes.go`
- Create: `internal/modules/book_parsers/handler/handler_test.go`
- Create: `internal/modules/book_parsers/module.go`
- Modify: `internal/app/api.go` (register `book_parsers` module routes)

**Interfaces:**
- Produces: `POST /v1/books/parse` (auth-required) accepting `{ "url": string }` and returning `ParsedBookDTO` (`source_key`, `name`, `author`, `isbn13`, `description`, `cover_image_url`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`).

- [ ] **Step 1: Write failing tests in `tiki/parser_test.go`**

Using `httptest.NewServer` serving `docs/ideas/add-book-flow/tiki_response.md` (and negative fixtures):
1. `TestSupports`: accepts `https://tiki.vn/...-p197655113.html`, `https://m.tiki.vn/...-p197655113.html?spid=197655115`; rejects `https://tiki.vn/nha-sach-tiki/c8322` and `https://fahasa.com/abc.html`.
2. `TestParse_TikiFixture`: parses `tiki_response.md` and asserts exact values: `SourceKey == "tiki_197655113"`, `Name == "Sách Người Thông Minh Học Tập Như Thế Nào (Tái bản 2022)"`, `Author == "Peak Learning"`, `Publisher == "Nhà Xuất Bản Lao Động"`, `Company == "Alphabooks"`, `Translator == "Vũ Thạch - Mai Linh"`, `PageCount == 412`, `Size == "13 x 20.5 cm"`, `CoverType == "Bìa mềm"`, `PublishedAt == 2022-09-01`, `Isbn13 == nil`, `len(ImageURLs) > 0`, `CoverImageURL == ImageURLs[0]`.
3. `TestParse_ErrorCases`: HTTP 403/500 and HTML missing `__NEXT_DATA__` return descriptive errors.

- [ ] **Step 2: Run parser tests to verify failure**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -v ./internal/modules/book_parsers/tiki/...`
Expected: FAIL (package/functions not defined).

- [ ] **Step 3: Implement `tiki/parser.go`**

Implement `Parser` with `NewParser(httpClient *http.Client)`, `Source() string`, `Supports(rawURL string) bool`, and `Parse(ctx context.Context, rawURL string) (ParsedBook, error)` (or shared `ParsedBook` type in `book_parsers/service` or `tiki` mapped in `service`). Extract `<script id="__NEXT_DATA__">`, decode `props.initialState.productv2.productData.response.data`, and map all fields + `specifications[].attributes`.

- [ ] **Step 4: Implement `service`, `handler`, `module.go`, and wire in `internal/app/api.go`**

- `service/service.go`: `ParseURL(ctx, rawURL)` validating URL and dispatching to registered `Parser`s. Add `service_test.go`.
- `handler/`: `ParseBookRequest` (`url` required), `ParsedBookDTO`, `POST /v1/books/parse` behind `middleware.RequireAuth(verifier)`, plus `handler_test.go`.
- `module.go` + `internal/app/api.go`: instantiate `book_parsers.New(...)` and call `RegisterRoutes(v1, verifier)`.

- [ ] **Step 5: Run all `book_parsers` tests**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && go test -race -count=1 ./internal/modules/book_parsers/...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/modules/book_parsers/ internal/app/api.go
git commit -m "feat(book_parsers): add Tiki parser and POST /v1/books/parse endpoint"
```

---

### Task 4: Frontend API Client, Types & Tiki URL Validator (`ob_web`)

**Files:**
- Modify: `src/app/_domains/books/types/index.ts`
- Modify: `src/app/_domains/books/apis/index.ts`
- Create: `src/app/_domains/books/utils/tikiUrl.ts`
- Create: `src/app/_domains/books/__tests__/tikiUrl.test.ts`

**Interfaces:**
- Consumes: `POST /v1/books/parse` and `POST /v1/my_books` contracts from Tasks 2–3.
- Produces: `ParsedBook`, `AddMyBookPayload`, updated `BookItem`, `booksApi.parseBookUrl(url)`, `booksApi.addMyBook(payload)`, `isValidTikiBookUrl(url)`.

- [ ] **Step 1: Write failing tests in `src/app/_domains/books/__tests__/tikiUrl.test.ts`**

Test `isValidTikiBookUrl`:
- Valid: `"https://tiki.vn/sach-abc-p197655113.html"`, `"https://www.tiki.vn/sach-abc-p197655113.html?spid=197655115"`, `"https://m.tiki.vn/sach-p123.html"`.
- Invalid: `""`, `"https://tiki.vn/nha-sach-tiki/c8322"`, `"https://fahasa.com/abc-p123.html"`, `"not-a-url"`.

- [ ] **Step 2: Run Vitest to verify failure**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm test -- src/app/_domains/books/__tests__/tikiUrl.test.ts`
Expected: FAIL (`tikiUrl` not found).

- [ ] **Step 3: Implement `tikiUrl.ts`, update `types/index.ts`, and update `apis/index.ts`**

- `tikiUrl.ts`: `export function isValidTikiBookUrl(raw: string): boolean` using `new URL(...)` + hostname check (`tiki.vn`, `www.tiki.vn`, `m.tiki.vn`) + pathname regex `/-p\d+\.html$/i`.
- `types/index.ts`: add `ParsedBook`, `AddMyBookPayload`, and extend `BookItem` with `source_key?`, `image_urls?`, `publisher?`, `company?`, `translator?`, `page_count?`, `size?`, `cover_type?`, `published_at?`, `user_uploaded_image_urls?`.
- `apis/index.ts`: add `parseBookUrl: async (url: string)` calling `POST /books/parse` and update `addMyBook` parameter type to `AddMyBookPayload`.

- [ ] **Step 4: Run tests & typecheck**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm test -- src/app/_domains/books/__tests__/tikiUrl.test.ts && npm run typecheck`
Expected: PASS, 0 type errors.

- [ ] **Step 5: Commit**

```bash
git add src/app/_domains/books/
git commit -m "feat(books): add Tiki URL validator, parseBookUrl API, and metadata types"
```

---

### Task 5: `AddToLibraryModal.tsx` Redesign & Upload Integration (`ob_web`)

**Files:**
- Modify: `src/app/_domains/books/components/AddToLibraryModal.tsx`
- Create: `src/app/_domains/books/__tests__/AddToLibraryModal.test.tsx`

**Interfaces:**
- Consumes: `booksApi.parseBookUrl`, `booksApi.addMyBook`, `isValidTikiBookUrl` (Task 4), and `uploadsApi` from `@domain/reviews` (or `src/app/_domains/reviews/apis/uploadsApi.ts`).

- [ ] **Step 1: Write failing component tests in `src/app/_domains/books/__tests__/AddToLibraryModal.test.tsx`**

Test cases (mocking `booksApi` and `uploadsApi`):
1. Shows validation error when blurring an invalid non-empty URL and does not call `parseBookUrl`.
2. Calls `booksApi.parseBookUrl` on `onBlur` (and `onPaste`) with a valid Tiki URL, populates `name`, `author`, detail fields (`publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`, `description`), and renders parsed `image_urls` preview.
3. On `parseBookUrl` failure, shows error message and preserves any `name` the user already typed.
4. Submits `addMyBook` with parsed `source_key`, edited metadata, `image_urls`, `cover_image_url`, and `user_uploaded_image_urls`.

- [ ] **Step 2: Run Vitest to verify failure**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm test -- src/app/_domains/books/__tests__/AddToLibraryModal.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement updated `AddToLibraryModal.tsx`**

Include:
- `Nhập thông tin sách bằng link` input + inline **Lấy thông tin** button + loading spinner; `onBlur` (skip if unchanged from last parsed URL) + `onPaste` + button click.
- Core fields: `Tên sách *`, `Tác giả`.
- Collapsible `Thông tin chi tiết` accordion: `ISBN`, `Kích thước`, `Số trang`, `Nhà xuất bản`, `Công ty phát hành`, `Dịch giả`, `Ngày xuất bản` (month + year selects), `Loại bìa`, `Mô tả`.
- Parsed Tiki `image_urls` preview strip + user photo upload (`Thêm ảnh của bạn`) using `uploadsApi` with remove (`×`) per uploaded photo.
- Disable submit while `parsing` or `uploading` or `submitting` is true; reset all state on successful save.

- [ ] **Step 4: Run tests & typecheck**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm test -- src/app/_domains/books/__tests__/AddToLibraryModal.test.tsx && npm run typecheck`
Expected: PASS, 0 type errors.

- [ ] **Step 5: Commit**

```bash
git add src/app/_domains/books/components/AddToLibraryModal.tsx src/app/_domains/books/__tests__/AddToLibraryModal.test.tsx
git commit -m "feat(books): support Tiki URL import, detail metadata, and photo uploads in AddToLibraryModal"
```

---

### Task 6: Full Verification & cURL Runbook (`ob_api` & `ob_web`)

**Files:**
- Create: `docs/ideas/add-book-flow/testings/localhost.md`

- [ ] **Step 1: Run full backend test suite and linter**

Run: `cd /Users/nhan/learning/ob_v2/ob_api && make test && make lint`
Expected: All Go tests pass with `-race`; `golangci-lint` reports 0 issues.

- [ ] **Step 2: Run full frontend test suite, typecheck, and lint**

Run: `cd /Users/nhan/learning/ob_v2/ob_web && npm run typecheck && npm run lint && npm test`
Expected: 0 type errors, 0 lint errors, all Vitest suites pass.

- [ ] **Step 3: Write `docs/ideas/add-book-flow/testings/localhost.md`**

Document cURL commands against `http://localhost:4000` (with `<JWT_TOKEN>` placeholder — no hardcoded credentials) covering:
1. `POST /v1/books/parse` (valid Tiki URL, invalid URL 400/422 case)
2. `POST /v1/my_books` (create from parsed Tiki payload with `source_key`, `image_urls`, metadata, and `user_uploaded_image_urls`; second user adding same `source_key` to verify deduplication)
3. `GET /v1/users/:slug/books` (verify returned metadata & `user_uploaded_image_urls`)

- [ ] **Step 4: Commit runbook**

```bash
git add docs/ideas/add-book-flow/testings/localhost.md
git commit -m "docs: add localhost cURL test runbook for add-book-by-tiki-url"
```
