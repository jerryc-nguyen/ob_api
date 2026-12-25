# Design Spec: Add Book by Tiki URL (`book_parsers` + `AddToLibraryModal`)

**Date:** 2026-12-25
**Status:** Draft for Review
**Repositories:**
- Backend: `/Users/nhan/learning/ob_v2/ob_api` (Go / Gin / pgx / sqlc)
- Frontend: `/Users/nhan/learning/ob_v2/ob_web` (Next.js / React / TypeScript / TanStack Query)

---

## 1. Overview & Goals

Enable users to quickly add a book to their personal library (`user_books`) by pasting a `tiki.vn` book product URL into the `Thêm sách vào thư viện` modal (`AddToLibraryModal.tsx`).

When the user finishes editing or pastes a valid Tiki URL, `ob_web` calls `ob_api` (`POST /v1/books/parse`) to fetch the Tiki page, parse `<script id="__NEXT_DATA__">`, and pre-fill the book form (core info, detailed metadata, and parsed gallery images). The user can review/edit any field, optionally upload their own photos (`user_uploaded_image_urls`), and save the book via `POST /v1/my_books`.

### Scope Boundaries
- **Included:**
  - `internal/modules/book_parsers` module in `ob_api` with `tiki` parser and `POST /v1/books/parse`.
  - Schema migration for `books` (`source_key`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`) and `user_books` (`user_uploaded_image_urls`).
  - `AddMyBook` deduplication (`SourceKey` -> `ProductKey`) and metadata persistence.
  - `AddToLibraryModal.tsx` updates: Tiki URL input with validation & auto-parse, detailed metadata accordion, parsed gallery preview, and user image upload via `uploads`.
- **Excluded (YAGNI):**
  - `quantity`, `weight`, `cost_price`.
  - Legacy lending/selling checkboxes (`lend`, `swap`, `sell`, `price`, `give_away`, `support_come_and_read`).
  - Downloading/re-hosting Tiki images onto S3 (Tiki CDN URLs are stored directly in `books.image_urls` / `books.cover_image_url`).
  - Parsers for other e-commerce sites (the `Parser` interface supports them later, but only `tiki` is implemented now).

---

## 2. Database Schema & Deduplication (`ob_api`)

### 2.1 Migration: `00017_add_book_metadata_and_source_key.sql`

Add columns to `books`:
- `source_key TEXT NOT NULL DEFAULT ''`
- `image_urls TEXT[] NOT NULL DEFAULT '{}'`
- `publisher TEXT NOT NULL DEFAULT ''`
- `company TEXT NOT NULL DEFAULT ''`
- `translator TEXT NOT NULL DEFAULT ''`
- `page_count INTEGER` (nullable)
- `size TEXT NOT NULL DEFAULT ''`
- `cover_type TEXT NOT NULL DEFAULT ''`
- `published_at TIMESTAMPTZ` (nullable)

Add partial unique index on `books`:
```sql
CREATE UNIQUE INDEX idx_books_source_key ON books (source_key) WHERE source_key <> '';
```

Add column to `user_books`:
- `user_uploaded_image_urls TEXT[] NOT NULL DEFAULT '{}'`

### 2.2 Deduplication Order in `AddMyBook`

Inside `Service.AddMyBook`, resolve the target catalog `books` row using the following lookup order:

1. **Lookup by `SourceKey` first** (when `strings.TrimSpace(input.SourceKey) != ""`):
   - Call `GetBookBySourceKey(ctx, sourceKey)`.
   - Catches exact Tiki product matches (e.g., `tiki_197655113`) even if the user edits the book title/author in the modal before saving, or if Tiki's title includes edition suffixes like `"(Tái bản 2022)"`.
2. **Lookup by `ProductKey` second**:
   - If `strings.TrimSpace(input.ProductKey) != ""`, use that explicit `ProductKey` and call `GetBookByProductKey`. (If explicitly provided and not found, return `apperr.NotFound` as existing catalog flow does.)
   - Otherwise, compute deterministic `productKey = generateProductKey(name, author)`:
     - Format: `<slugified_name>-wr-by-<slugified_author_or_na>`.
     - Normalize Vietnamese diacritics to ASCII lowercase, strip invisible characters, remove duplicated author substring from `name` (mirroring `Shoppe::Product#generate_product_key`), collapse repeated `-` to `-`, and use `na` when `author` is empty.
   - Call `GetBookByProductKey(ctx, productKey)`.
3. **If existing catalog book is found:**
   - Check `GetActiveUserBookByUserAndBook(userID, book.ID)`. If already active for this user, return the existing `BookItem` with `created = false`.
   - Otherwise, within a transaction:
     - If `input.SourceKey != ""` and `book.SourceKey == ""`, backfill `books.source_key = input.SourceKey` (ignoring if another row already claimed that `source_key`).
     - Insert `user_books` with `custom_name`, `custom_author`, `custom_description` (set only when non-empty and different from the catalog book's values) and `user_uploaded_image_urls`.
     - Increment `books.owners_count`.
4. **If no catalog book is found:**
   - Validate `name` is non-empty (`apperr.Validation` if empty).
   - Default `cover_image_url` to `image_urls[0]` when `cover_image_url` is empty and `len(image_urls) > 0`.
   - Set `slug = productKey` (falling back to `productKey + "-" + random4Hex()` only if `slug` already exists on another book).
   - Insert `books` row with all metadata fields, insert `user_books` row with `user_uploaded_image_urls`, and enqueue search index upsert.

---

## 3. `book_parsers` Module & API Contracts (`ob_api`)

### 3.1 Module Structure (`internal/modules/book_parsers`)

- `module.go`: Wires `tiki.NewParser(...)`, `service.New(...)`, and `handler.New(...)`; registers `POST /v1/books/parse` behind `middleware.RequireAuth(verifier)`.
- `service/service.go`:
  - Defines `Parser` interface:
    ```go
    type Parser interface {
        Source() string
        Supports(rawURL string) bool
        Parse(ctx context.Context, rawURL string) (ParsedBook, error)
    }
    ```
  - Validates the incoming URL (`url.ParseRequestURI`), finds a supporting parser, and delegates `Parse`.
  - Returns `apperr.Validation` for empty/invalid/unsupported URLs.
- `tiki/parser.go`:
  - **URL validation & ID extraction:**
    - Accepts `http`/`https` URLs whose host is `tiki.vn`, `www.tiki.vn`, or `m.tiki.vn` and whose path matches `-p(\d+)\.html` (allowing optional query parameters such as `?spid=...`).
  - **HTTP fetch:**
    - Uses `http.Client` with a 10s timeout and browser-like headers (`User-Agent`, `Accept`, `Accept-Language: vi-VN,vi;q=0.9`).
    - Returns an upstream error (`apperr.BadRequest` / `apperr.Internal` per platform error conventions) on non-200 status or network failure.
  - **`__NEXT_DATA__` extraction & mapping:**
    - Extracts JSON inside `<script id="__NEXT_DATA__" ...>...</script>`.
    - Reads `props.initialState.productv2.productData.response.data`.
    - Maps fields:
      - `source_key`: `"tiki_" + strconv.FormatInt(data.ID, 10)`
      - `name`: `data.Name`
      - `author`: comma-joined `data.Authors[].Name`
      - `description`: `data.Description`
      - `image_urls`: `data.Images` selecting `large_url` (fallback `base_url`, then `medium_url`), deduplicated and non-empty
      - `cover_image_url`: `image_urls[0]` (fallback `data.ThumbnailURL`)
      - `specifications[].attributes` matched by `code`:
        - `manufacturer` -> `publisher`
        - `publisher_vn` -> `company`
        - `dich_gia` -> `translator` (collapse embedded newlines/extra spaces)
        - `number_of_page` -> `page_count` (`*int32`)
        - `dimensions` -> `size`
        - `book_cover` -> `cover_type`
        - `publication_date` -> `published_at` (`*time.Time`, parsing `"2006-01-02 15:04:05"` or `"2006-01-02"`)
        - `isbn13` / `isbn` -> `isbn13` (`*int64`, only if 13-digit numeric; `data.SKU` is Tiki's internal SKU and is not mapped to `isbn13`)

### 3.2 HTTP Endpoints

#### `POST /v1/books/parse` (Auth Required)
Request:
```json
{
  "url": "https://tiki.vn/sach-nguoi-thong-minh-hoc-tap-nhu-the-nao-tai-ban-2022-p197655113.html"
}
```
Response (`200 OK`):
```json
{
  "status": true,
  "message": "Đã lấy thông tin sách",
  "data": {
    "source_key": "tiki_197655113",
    "name": "Sách Người Thông Minh Học Tập Như Thế Nào (Tái bản 2022)",
    "author": "Peak Learning",
    "isbn13": null,
    "description": "<p>...</p>",
    "cover_image_url": "https://salt.tikicdn.com/cache/w1200/...",
    "image_urls": ["https://salt.tikicdn.com/cache/w1200/..."],
    "publisher": "Nhà Xuất Bản Lao Động",
    "company": "Alphabooks",
    "translator": "Vũ Thạch - Mai Linh",
    "page_count": 412,
    "size": "13 x 20.5 cm",
    "cover_type": "Bìa mềm",
    "published_at": "2022-09-01T00:00:00Z"
  }
}
```

#### `POST /v1/my_books` (Updated Request & Response DTO)
- `AddMyBookRequest` adds: `source_key`, `cover_image_url`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`, `user_uploaded_image_urls`.
- `BookDTO` adds: `source_key`, `image_urls`, `publisher`, `company`, `translator`, `page_count`, `size`, `cover_type`, `published_at`, `user_uploaded_image_urls`.

---

## 4. Frontend Modal & Upload Flow (`ob_web`)

### 4.1 `AddToLibraryModal.tsx` Updates

1. **Link Import Section (top of modal):**
   - Input labeled `Nhập thông tin sách bằng link` (placeholder e.g. `https://tiki.vn/...-p123456.html`) paired with an inline **Lấy thông tin** button and loading spinner.
   - Client-side validator: accepts `https?://(www\.|m\.)?tiki\.vn/.*-p\d+\.html`. Shows inline error if non-empty and invalid.
   - Auto-parse triggers:
     - `onBlur`: when URL is valid and differs from the last successfully parsed URL.
     - `onPaste`: inspects clipboard text; if valid Tiki URL, updates state and triggers parse immediately.
     - Clicking **Lấy thông tin**: manually triggers/retries parse.
   - On success: populates `sourceKey`, `name`, `author`, `description`, `isbn13`, `publisher`, `company`, `translator`, `pageCount`, `size`, `coverType`, `publishedAt` (month/year), `imageUrls`, and `coverImageUrl`, and expands the detail accordion if any detail fields were populated. All fields remain editable.
   - On failure: shows inline error + toast without clearing fields the user already entered.

2. **Core & Detail Fields:**
   - Core: `Tên sách *`, `Tác giả`.
   - Collapsible `Thông tin chi tiết` accordion: `ISBN`, `Kích thước`, `Số trang`, `Nhà xuất bản`, `Công ty phát hành`, `Dịch giả`, `Ngày xuất bản` (month + year selects), `Loại bìa`, `Mô tả`.

3. **Images Section:**
   - **Parsed Tiki Gallery:** Read-only thumbnail strip when `imageUrls.length > 0`, indicating the first image is the default cover.
   - **User Uploads:** Upload button reusing the presigned S3 upload flow (`uploadsApi.ts`) to upload user photos and store resulting URLs in `userUploadedImageUrls`, with thumbnail previews and remove (`×`) buttons.
   - Disable submit (`Lưu vào thư viện`) while parsing or uploads are in progress.

---

## 5. Testing & Verification Plan

- **`ob_api` (`go test ./...`):**
  - `tiki.Parser` unit tests using `docs/ideas/add-book-flow/tiki_response.md` fixture + error cases (invalid URL, non-Tiki host, missing `__NEXT_DATA__`, partial specifications).
  - `books/service` unit tests for `AddMyBook`: `SourceKey` -> `ProductKey` dedup order, deterministic `generateProductKey` (Vietnamese diacritics, empty author `na`, repeated author removal), `cover_image_url` defaulting to `image_urls[0]`, metadata persistence, and `user_uploaded_image_urls`.
  - Handler tests for `POST /v1/books/parse` and `POST /v1/my_books`.
- **`ob_web`:**
  - `AddToLibraryModal` tests: Tiki URL validation, `onBlur`/`onPaste`/button parse triggers, pre-filling & editing fields, user image upload state, and final `addMyBook` payload.
- **Documentation Gate:**
  - Generate cURL test runbook in `docs/ideas/add-book-flow/testings/localhost.md` covering `POST /v1/books/parse` and `POST /v1/my_books` (note: Go project uses `go test` / `go vet` rather than RuboCop/RSpec).
