# Go Backend Architecture Blueprint & Rules (Modular Monolith — Production Grade)

> **Phạm vi:** Tài liệu kiến trúc chuẩn production và bộ quy tắc bắt buộc (cho cả Developer và AI Coding Agent) khi chuyển đổi backend `ob_v2` từ Ruby on Rails (`api_rails`) sang Go (`/Users/nhan/learning/ob_v2/api`).
>
> **Kế thừa tư duy từ:** `api_rails/docs/ror-architecture.md` & `docs/ideas/convert-rails-to-go/go-mappings.md`.

---

## 1. Quyết định Kiến trúc Cốt lõi (Core Architectural Decisions)

1. **Phong cách kiến trúc:** **Pragmatic Vertical-Slice Modular Monolith** — mỗi bounded context tự đóng gói toàn bộ luồng từ HTTP Handler → Service (Use Case + Shared Domain Logic) → Store (`sqlc` riêng) → Worker (`River`), giao tiếp chéo qua Go Interfaces (`internal/contracts`) và Transactional Async Jobs (`River`).
2. **API Contract Parity 100% cho `web/`:** Giữ nguyên toàn bộ route prefix `/api/v1/*`, JSON response envelope `{ status, code, data, message }`, pagination `meta`, và cơ chế JWT Auth (`Authorization: Bearer <token>` + `X-Api-Token`) để frontend `web/` chạy mà không cần sửa đổi.
3. **Chuẩn hóa DB Schema mới (Clean Normalized Schema):** Loại bỏ hoàn toàn legacy Rails schema (`shoppe_products`, `shoppe_attachments`, STI `posts`, polymorphic `comments`/`votes`). Mỗi module sở hữu tập bảng riêng rõ ràng trên PostgreSQL; dữ liệu từ DB cũ sẽ được migrate sau theo kịch bản riêng.
4. **Dual Binary + PostgreSQL-only:**
   - `cmd/api`: HTTP API server (Gin) + River ở chế độ **Insert-Only** (chỉ enqueue job, không chạy worker).
   - `cmd/worker`: Background worker process chạy River **Full Worker Mode** (xử lý async jobs, rating recalculation, search projection).
   - Không phụ thuộc Redis — dùng PostgreSQL (`pgx/v5` + `River` + FTS `tsvector`/`pg_trgm`) làm hạ tầng dữ liệu và hàng đợi duy nhất.

### Technology Stack (Đã chốt)

| Thành phần / Tầng kiến trúc | Go Stack | Vai trò trong kiến trúc |
|---|---|---|
| **Web Framework & Routing** | `gin-gonic/gin` | HTTP routing (`/api/v1`), middleware pipeline, request binding/validation (`go-playground/validator`). |
| **Database Driver & Pool** | `jackc/pgx/v5` (`pgxpool`) | Driver PostgreSQL thuần hiệu năng cao, connection pooling, explicit transactions (`pgx.Tx`). |
| **Database Access / Query** | `sqlc` (multi-package) | Sinh Go code type-safe từ SQL thuần theo từng module; sinh `Querier` interface; **không ORM, không N+1 ẩn**. |
| **Database Migrations** | `pressly/goose/v3` | Quản lý toàn bộ DDL/DML migrations trong `migrations/` (`.sql` Up/Down và `.go` data migrations). |
| **Background Jobs** | `riverqueue/river` (`riverpgxv5`) | Transactional enqueueing trên cùng `pgx.Tx` với DB write (Transactional Outbox miễn phí). |
| **Configuration / Env** | `caarlos0/env/v11` (+ `godotenv` ở local dev) | Parse và validate toàn bộ config vào typed struct ngay lúc khởi động (fail-fast). |
| **Structured Logging** | `log/slog` (Go stdlib) | JSON structured logging trên staging/prod, gắn `request_id` / `job_id` qua `context.Context`. |
| **HTML Sanitization** | `microcosm-cc/bluemonday` | Thay thế `Shared::Helpers::HtmlTextCleaner` / gem `sanitize` cho nội dung review & comment. |
| **API Documentation** | `swaggo/swag` + `gin-swagger` | Sinh OpenAPI/Swagger spec từ comment annotations trên Gin handlers. |
| **Testing & Mocking** | `testing` + `stretchr/testify` + `vektra/mockery` | Unit test với mocked `sqlc.Querier` / `contracts`, integration test với Postgres thật + `rivertest`, luôn chạy `-race`. |
| **Lint & Architecture Guard** | `golangci-lint` (`depguard`) | Tự động chặn vi phạm ranh giới module và layer ngay lúc build/CI. |
| **Dev Hot Reload** | `air-verse/air` | Auto-rebuild và restart local dev server khi lưu file `.go`. |

---

## 2. Cấu trúc Thư mục Dự án (Project Directory Layout)

### 2.1. Cấu trúc Repo cấp cao (`/Users/nhan/learning/ob_v2/api`)

```text
api/
├── cmd/
│   ├── api/
│   │   └── main.go                     # Entrypoint HTTP API binary (Gin + River Insert-Only)
│   └── worker/
│       └── main.go                     # Entrypoint Background Worker binary (River Full Worker)
├── internal/
│   ├── app/                            # Composition Root (Manual Dependency Injection)
│   │   ├── api.go                      # Wire pgxpool, River Insert-Only, modules, Gin router, HTTP server
│   │   └── worker.go                   # Wire pgxpool, module contracts, River workers & queues
│   ├── config/
│   │   └── config.go                   # Typed Config structs với caarlos0/env (fail-fast)
│   ├── platform/                       # Hạ tầng dùng chung (TUYỆT ĐỐI KHÔNG chứa business logic)
│   │   ├── apperr/                     # Chuẩn hóa AppError (NotFound, Validation, Unauthorized, Forbidden, Conflict, Internal)
│   │   ├── db/                         # pgxpool constructor, TxManager (Unit of Work), Postgres error inspector
│   │   ├── httpkit/                    # Envelope {status,code,data,message}, Error mapper, Pagination helper
│   │   ├── logger/                     # log/slog setup (JSON/Text) + context field extractor
│   │   ├── middleware/                 # RequestID, Recovery, SlogLogger, CORS, OptionalAuth, RequireAuth
│   │   ├── queue/                      # River client factories (NewInsertOnlyClient, NewWorkerClient)
│   │   └── sanitizer/                  # HTML sanitizer wrapper (thay HtmlTextCleaner)
│   ├── contracts/                      # Cổng giao tiếp Public giữa các module (thay Public:: trong Rails)
│   │   ├── auth.go                     # UserReader (GetByID, GetByIDs, GetBySlug), Actor context struct
│   │   ├── books.go                    # BookReader (GetBySlugOrID, GetByIDs), BookSummary DTO
│   │   ├── collections.go              # CollectionReader
│   │   ├── reviews.go                  # ReviewStatsReader (GetBookRatingStats)
│   │   └── events.go                   # River JobArgs + Queue names dùng chung cho cross-module async events
│   └── modules/                        # 5 Bounded Contexts của ob_v2
│       ├── auth/
│       ├── books/
│       ├── reviews/
│       ├── collections/
│       └── search/
├── migrations/                         # Goose SQL migrations — 1 nguồn sự thật duy nhất cho DB & sqlc
│   ├── 00001_enable_extensions.sql
│   ├── 00002_create_users_and_oauth_accounts.sql
│   ├── 00003_create_books_tables.sql
│   ├── 00004_create_reviews_comments_votes.sql
│   ├── 00005_create_collections_tables.sql
│   └── 00006_create_search_documents.sql
├── docs/                               # Swagger artifacts sinh bởi swaggo/swag
├── sqlc.yaml                           # Multi-package config: mỗi module generate store/gen riêng
├── .golangci.yml                       # Linter + depguard enforce Modular Monolith boundaries
├── .mockery.yaml                       # Config sinh mock cho interfaces (contracts & sqlc Querier)
├── .air.toml                           # Hot reload config cho local dev
├── Makefile                            # dev-api, dev-worker, migrate-up, sqlc, swag, mock, lint, test
├── Dockerfile                          # Multi-stage build tạo image gọn cho cmd/api & cmd/worker
├── go.mod
└── go.sum
```

### 2.2. Cấu trúc bên trong 1 Module (`internal/modules/<module>/`)

> **Tài liệu chi tiết:** Quy tắc thiết kế Module & Feature Sub-Modules, sơ đồ phụ thuộc (zero circular imports) và checklist tạo feature mới được chuẩn hóa đầy đủ tại **[module-feature-architecture.md](./module-feature-architecture.md)**.

Kế thừa quy tắc từ `ror-architecture.md` và mở rộng theo mô hình **Feature Sub-Modules**:
- **Module nhỏ (1–2 features, ≤ 5 use cases — ví dụ `auth`, `search`, `uploads`, `book_parsers`):** Giữ phẳng trực tiếp theo layer dưới `internal/modules/<module>/` (`module.go`, `public.go`, `handler/`, `service/`, `store/`).
- **Module lớn (≥ 3 features hoặc ≥ 6 use cases — ví dụ `books`):** Chia theo **feature sub-package** (`<feature>/`) ngay dưới `internal/modules/<module>/`, trong khi vẫn giữ `module.go`, `public.go`, `store/`, `presenter/` (nếu dùng chung giữa ≥ 2 features) và `worker/` ở root của module. Không import chéo giữa các `<feature>/` với nhau.

Ví dụ chuẩn hiện tại (`internal/modules/books/` — xem đầy đủ trong [module-feature-architecture.md](./module-feature-architecture.md)):

```text
internal/modules/books/
├── module.go                           # Composition root nội bộ: New(deps), RegisterRoutes(v1, verifier), Set* wiring
├── errors.go                           # Module-level sentinel errors (dùng chung giữa các features nếu cần)
├── public.go                           # Implement contracts.BookReader (cổng duy nhất cho module khác gọi vào)
├── public_test.go                      # Unit tests cho Public* adapter (e.g. numeric ID lookup fast-path)
├── store/                              # Shared persistence sở hữu riêng bởi module (tương đương app/models/)
│   ├── queries/
│   │   ├── books.sql                   # Pure SQL queries cho bảng books & book_attachments
│   │   └── user_books.sql              # Pure SQL queries cho bảng user_books
│   └── gen/                            # Auto-generated bởi sqlc (Querier interface, Queries struct, models)
├── presenter/                          # (Optional) Shared domain view structs & DTO mappers dùng bởi >= 2 features
│   └── book.go                         # BookItem, BookDTO, BookItemFromCatalog, ToBookDTO, ToBookDTOs
├── catalog/                            # Feature 1: Public catalog & book detail (GET /books, GET /books/:slug)
│   ├── dto.go                          # Feature-local request/response DTOs
│   ├── service.go                      # Use cases: ListBooks, GetBookDetail
│   ├── handler.go                      # Gin handlers: List, Detail (1-line delegation sang service)
│   └── handler_test.go
├── library/                            # Feature 2: Personal library (GET /users/:slug/books, /my_books)
│   ├── dto.go                          # AddMyBookRequest, UpdateMyBookRequest, UserBooksDTO
│   ├── service.go                      # Service struct, TxManager, River helper
│   ├── add_my_book.go                  # 1 file = 1 complex use case (SourceKey -> ProductKey dedup)
│   ├── update_my_book.go
│   ├── delete_my_book.go
│   ├── list_user_books.go
│   ├── slug.go                         # Feature-local domain helper (GenerateProductKey)
│   ├── handler.go                      # Gin handlers: UserBooks, Add, Update, Delete
│   ├── service_test.go
│   └── handler_test.go
├── bookmark/                           # Feature 3: Save/unsave book to shelf (POST /books/bookmark)
│   ├── dto.go                          # BookmarkRequest, BookmarkDTO
│   ├── service.go                      # Gọi contracts.ShelfToggler (không chạm trực tiếp bảng của module tags)
│   ├── handler.go                      # Gin handler: Toggle
│   └── handler_test.go
└── worker/                             # River Job Workers do module này sở hữu (chỉ wire ở cmd/worker)
    └── recalculate_rating_worker.go    # Lắng nghe contracts.ReviewRatingChangedArgs để update bảng books
```

---

## 3. Ánh xạ Tầng Kiến trúc, Quy tắc Trách nhiệm & Hướng Phụ thuộc

### 3.1. Bảng Ánh xạ Layer (Rails `ror-architecture.md` → Go)

> Lưu ý: Với module lớn chia theo **feature sub-modules** (như `books/`), các layer `handler/`, `service/`, `dto.go` nằm gọn bên trong từng package `<feature>/` (`<feature>/handler.go`, `<feature>/service.go`, `<feature>/dto.go`) và DTO dùng chung giữa ≥ 2 features đặt tại `presenter/` — chi tiết xem [module-feature-architecture.md](./module-feature-architecture.md).

| Rails Layer (`ror-architecture.md`) | Go Layer (`internal/modules/<m>/`) | Trách nhiệm & Quy tắc Bắt buộc |
|---|---|---|
| **Grape API** (`api.rb`) | `handler/routes.go` + `handler/*_handler.go` | Khai báo route, gắn auth middleware, bind & validate HTTP params (`c.ShouldBindJSON` / `c.ShouldBindQuery` với `binding:"..."`), **gọi đúng 1 dòng sang `service/`**, ánh xạ kết quả sang DTO và trả qua `httpkit`. **KHÔNG chứa business logic, KHÔNG gọi `store/` hay `pgxpool`.** |
| **Operations** (`operations/`) | `service/<use_case>.go` | **Application Boundary (Self-contained Use Case).** Nhận `ctx`, `Actor` (nếu auth), và `Input` struct; validate business rules & quyền sở hữu; quản lý DB transaction qua `TxManager`; gọi `store/gen` (`sqlc`), `contracts.*`, và `river.InsertTx`; áp dụng pagination (`LIMIT`/`OFFSET` + count); trả Domain Result hoặc `apperr`. |
| **Services** (`services/`) | `service/<shared_domain>.go` | **Shared Domain Logic ONLY.** Chỉ tồn tại khi logic nghiệp vụ được dùng chung bởi **≥ 2 use cases** (ví dụ: `jwt.go`, `oauth_verifier.go`, `slug_generator.go`). Cấm tuyệt đối tạo service wrapper pass-through 1-1. |
| **Queries** + **Models** (`queries/`, `app/models/`) | `store/queries/*.sql` → `store/gen/` (`sqlc`) | SQL thuần được `sqlc` kiểm chứng kiểu dữ liệu lúc biên dịch. Chỉ thao tác trên **bảng thuộc quyền sở hữu của module**. Không trả HTTP response envelope; trả raw rows/records cho `service/` xử lý. |
| **Serializers / Presenters** (`serializers/`) | `handler/dto.go` | Struct DTO kèm `json:"..."` tags tường minh (ví dụ `toBookResponse(...)`). Giữ 100% tương thích JSON field names cho frontend `web/`. Không reflection nặng. |
| **`Public::` Interface** | `internal/contracts/*.go` + `public.go` | Cổng giao tiếp đồng bộ duy nhất giữa các module. Module tiêu thụ chỉ import `internal/contracts`, không bao giờ import package nội bộ của module khác. |
| **Background Jobs** (Sidekiq / SolidQueue) | `worker/*_worker.go` + `contracts/events.go` | Job Args đặt ở `internal/contracts/events.go` (nhẹ, không dependency) để `cmd/api` enqueue; Worker implementation đặt ở `internal/modules/<m>/worker/` và chỉ đăng ký trong `cmd/worker`. |

### 3.2. Hướng Phụ thuộc (Dependency Direction)

Mọi phụ thuộc đi theo **1 chiều duy nhất từ ngoài vào trong** — không bao giờ có vòng lặp (circular import):

```mermaid
flowchart TD
    CMD_API["cmd/api (HTTP Binary)"] --> APP_API["internal/app/api.go"]
    CMD_WRK["cmd/worker (Worker Binary)"] --> APP_WRK["internal/app/worker.go"]

    APP_API --> HANDLER["modules/<m>/handler (Gin Routes + DTOs)"]
    APP_WRK --> WORKER["modules/<m>/worker (River Workers)"]

    HANDLER -- "1-line delegation" --> SERVICE["modules/<m>/service (Use Cases + Shared Domain)"]
    WORKER --> SERVICE

    SERVICE --> STORE["modules/<m>/store/gen (sqlc Querier)"]
    SERVICE --> CONTRACTS["internal/contracts (Public Interfaces + JobArgs)"]
    SERVICE --> PLATFORM["internal/platform (db/TxManager, queue, apperr, sanitizer)"]

    PUBLIC["modules/<other>/public.go"] -. "implements" .-> CONTRACTS
    APP_API -. "wires implementation" .-> PUBLIC
    APP_WRK -. "wires implementation" .-> PUBLIC
```

### 3.3. Composition Root & Manual DI (`internal/app/`)

Không dùng DI framework dựa trên reflection hay magic runtime (như `fx`/`dig`). Sử dụng **Manual Constructor Injection** tại `internal/app/api.go` và `internal/app/worker.go`:
- Mọi dependency hiện rõ ràng lúc biên dịch (compile-time safety).
- Tách bạch rõ `app/api.go` (chỉ wire HTTP handlers + River Insert-Only client) và `app/worker.go` (chỉ wire River workers + contracts cần thiết).
- Thứ tự wire trong `internal/app/`:
  1. Khởi tạo `platform` (`logger`, `pgxpool`, `TxManager`, `riverClient`).
  2. Khởi tạo `store` (`sqlc.New(pool)`) và `public` adapters (`authPublic`, `booksPublic`, `reviewsPublic`, `collectionsPublic`).
  3. Khởi tạo từng `module.New(Deps{...})` và truyền `contracts` cần thiết.
  4. Đăng ký routes (`mod.RegisterRoutes(v1Group)`) ở `cmd/api`, hoặc đăng ký workers (`mod.RegisterWorkers(riverWorkers)`) ở `cmd/worker`.

---

## 4. Quyền sở hữu Dữ liệu, Schema Chuẩn hóa & Chiến lược `sqlc`

### 4.1. Bảng Quyền sở hữu Schema theo 5 Bounded Contexts của `ob_v2`

Mọi bảng đều có `id BIGSERIAL PRIMARY KEY` (hoặc `UUID` thống nhất nếu cần; khuyến nghị `BIGINT GENERATED ALWAYS AS IDENTITY` để tương thích 100% kiểu số nguyên `id: Integer` trong API contract hiện tại với `web/`), `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`.

| Module | Bảng sở hữu (Schema mới chuẩn hóa) | Ghi chú Thiết kế & Thay thế từ Rails Legacy |
|---|---|---|
| **`auth`** | `users`, `oauth_accounts` | Chuẩn hóa từ `users` + `oauths`. `oauth_accounts` có `UNIQUE (provider, uid)` và FK `user_id -> users(id)`. |
| **`books`** | `books`, `book_attachments`, `user_books` | Thay thế `shoppe_products`, `product_details`, `book_details`, `shoppe_attachments`. Tách rõ: `books` là catalog sách chuẩn (chứa `product_key UNIQUE`, `slug UNIQUE`, `isbn13`, `rating_average`, `rating_count`, `owners_count`); `book_attachments` lưu ảnh bìa/tài nguyên; `user_books` lưu tủ sách cá nhân của user (`user_id`, `book_id`, `deleted_at` soft delete). |
| **`reviews`** | `reviews`, `comments`, `votes` | Thay thế STI `posts` bằng bảng `reviews` tường minh (`book_id`, `user_id`, `title`, `content`, `content_html`, `vote_star` CHECK `0..5`, `cached_votes_up`, `comments_count`, `deleted_at`). `comments` gắn trực tiếp `review_id` + `parent_id` (bỏ polymorphic; tầng `handler/dto.go` vẫn nhận `commentable_type` = `"Post"`/`"ProductReview"` & `commentable_id` từ `web/` rồi map sang `ReviewID`). `votes` dùng `target_type TEXT CHECK (target_type IN ('review', 'comment', 'collection_book'))`, `target_id BIGINT`, `UNIQUE (user_id, target_type, target_id)` (tầng `handler/dto.go` map `votable_type` `"Post"`/`"ProductReview"` → `'review'`, `"Comment"` → `'comment'`, `"ProductCollection"` → `'collection_book'`). |
| **`collections`** | `collections`, `collection_books` | Thay thế `collections` + `product_collections`. `collections` chứa `owner_id`, `slug`, `collection_type` (`collection`/`shelf`/`vote`), `books_count`. `collection_books` có `UNIQUE (collection_id, book_id)` + `votes_count`. |
| **`search`** | `search_documents` | **Read Projection sở hữu riêng bởi `search`:** `entity_type` (`book`/`collection`), `entity_id`, `slug`, `title`, `subtitle` (author), `body`, `metadata JSONB`, `tsv TSVECTOR` (GIN index), `search_text TEXT` (GIN `gin_trgm_ops` + `unaccent` hỗ trợ tiếng Việt có dấu & không dấu). Đồng bộ bất đồng bộ qua River jobs. |
| **`platform/queue`** | `river_job`, `river_leader`, ... | Quản lý bằng River migrator tích hợp vào lệnh `make migrate-up`. |

> **Quy tắc Foreign Key xuyên module:**
> - **Cùng module:** Dùng `FOREIGN KEY` cứng (`book_attachments.book_id -> books.id`, `collection_books.collection_id -> collections.id`).
> - **Khác module:** Lưu logical reference ID (`reviews.book_id`, `reviews.user_id`, `user_books.user_id`) kèm index; **hạn chế FK cascade xuyên module** để không khóa chặt vòng đời xóa dữ liệu giữa các bounded context.

### 4.2. Cấu hình Multi-Package `sqlc.yaml`

Mỗi module chỉ compile các file `.sql` của riêng mình thành 1 package `store/gen` độc lập:

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/modules/auth/store/queries"
    gen:
      go:
        package: "gen"
        out: "internal/modules/auth/store/gen"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_empty_slices: true
        emit_json_tags: false
        emit_pointers_for_null_types: true

  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/modules/books/store/queries"
    gen:
      go:
        package: "gen"
        out: "internal/modules/books/store/gen"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_empty_slices: true
        emit_json_tags: false
        emit_pointers_for_null_types: true

  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/modules/reviews/store/queries"
    gen:
      go:
        package: "gen"
        out: "internal/modules/reviews/store/gen"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_empty_slices: true
        emit_json_tags: false
        emit_pointers_for_null_types: true

  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/modules/collections/store/queries"
    gen:
      go:
        package: "gen"
        out: "internal/modules/collections/store/gen"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_empty_slices: true
        emit_json_tags: false
        emit_pointers_for_null_types: true

  - engine: "postgresql"
    schema: "migrations"
    queries: "internal/modules/search/store/queries"
    gen:
      go:
        package: "gen"
        out: "internal/modules/search/store/gen"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_empty_slices: true
        emit_json_tags: false
        emit_pointers_for_null_types: true
```

**Vì sao `emit_json_tags: false` là quy tắc bắt buộc?**
Tắt JSON tags trên struct của `sqlc` giúp **ép ở mức cấu trúc** không ai có thể truyền thẳng DB row vào `c.JSON(...)` — mọi response bắt buộc đi qua `handler/dto.go` để bảo vệ API contract cho `web/` và tránh vô tình lộ cột nhạy cảm (`oauth_token`, `deleted_at`, `searchable_text`).

### 4.3. Quy ước Migration với `goose`

- Mọi migration nằm trong `migrations/` theo định dạng `YYYYMMDDHHMMSS_<mo_ta>.sql` (hoặc số thứ tự tăng dần), luôn có đủ `-- +goose Up` và `-- +goose Down`.
- Trên production, áp dụng chiến lược **Expand & Contract** (thêm cột nullable / index `CREATE INDEX CONCURRENTLY` dùng `-- +goose NO TRANSACTION`, backfill dữ liệu, sau đó mới bỏ cột cũ) để đảm bảo **zero-downtime deploy** khi chạy song song `cmd/api` và `cmd/worker`.
- River schema migrations chạy trước hoặc tích hợp cùng step release (`river migrate-up` / `rivermigrate.New(riverpgxv5.New(pool), nil).Migrate(ctx, rivermigrate.DirectionUp, nil)`).

### 4.4. Transaction Management (`TxManager` — Unit of Work trên `pgx/v5`)

Đặt tại `internal/platform/db/tx.go` để loại bỏ boilerplate `Begin / defer Rollback / Commit` và đảm bảo an toàn khi panic:

```go
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TxManager interface {
	WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error
}

type PgxTxManager struct {
	pool *pgxpool.Pool
}

func NewTxManager(pool *pgxpool.Pool) *PgxTxManager {
	return &PgxTxManager{pool: pool}
}

func (m *PgxTxManager) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) (err error) {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err = fn(ctx, tx); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
```

---

## 5. Giao tiếp Cross-Module & Kiến trúc Dual-Binary River

### 5.1. Hai Kênh Giao tiếp Duy nhất giữa các Module

```mermaid
sequenceDiagram
    autonumber
    participant Web as Frontend (web/)
    participant API as cmd/api (reviews/service)
    participant BooksC as contracts.BookReader (in-process)
    participant PG as PostgreSQL (Single pgx.Tx)
    participant Worker as cmd/worker (books/worker)
    participant RevStats as contracts.ReviewStatsReader

    Web->>API: POST /api/v1/reviews
    API->>BooksC: GetBookRef(ctx, slug/id) [Sync Read]
    BooksC-->>API: BookRef{ID, ProductKey}
    API->>PG: BEGIN TX
    API->>PG: INSERT INTO reviews (...)
    API->>PG: river.InsertTx(ReviewRatingChangedArgs{BookID})
    API->>PG: COMMIT TX
    API-->>Web: 201 { status: true, code: 201, data: ReviewDTO }

    Note over PG,Worker: Async (Decoupled Process)
    Worker->>PG: Poll river_job (queue: rating)
    Worker->>RevStats: GetBookRatingStats(ctx, bookID)
    RevStats-->>Worker: {Count, Average}
    Worker->>PG: UPDATE books SET rating_average, rating_count WHERE id = $1
```

#### Kênh 1 — Đồng bộ (Sync Read / Validation): `internal/contracts`
- **Khi nào dùng:** Kiểm tra tồn tại entity, xác thực quyền, hoặc hydrate dữ liệu hiển thị cho API response.
- **Quy tắc chống N+1 bắt buộc:** Mọi contract phục vụ danh sách (Feed, Reviews, Collections) **phải cung cấp phương thức batch** nhận slice IDs và trả `map[int64]DTO`:
  ```go
  // internal/contracts/auth.go
  type UserSummary struct {
      ID        int64
      Name      string
      Slug      string
      AvatarURL string
  }

  type UserReader interface {
      GetByID(ctx context.Context, id int64) (UserSummary, error)
      GetByIDs(ctx context.Context, ids []int64) (map[int64]UserSummary, error) // Chống N+1
      GetBySlug(ctx context.Context, slug string) (UserSummary, error)
  }
  ```

#### Kênh 2 — Bất đồng bộ (Async Side-Effects & Projections): River Transactional Enqueueing
- **Khi nào dùng:** Mọi thao tác ghi chéo ranh giới module hoặc side-effect không cần chặn HTTP response:
  1. **Recalculate Book Rating** (thay `Reviews::Services::RatingRecalculatorService` vốn ghi chéo bảng trong Rails): `reviews` enqueue `contracts.ReviewRatingChangedArgs{BookID}` trong cùng `pgx.Tx` → `books/worker` tiêu thụ và tự `UPDATE books`.
  2. **Sync Collection Book Votes Count:** Khi user vote `ProductCollection` (`target_type = 'collection_book'`), `reviews` enqueue `contracts.CollectionBookVoteChangedArgs{CollectionBookID}` trong cùng `pgx.Tx` → `collections/worker` tự cập nhật `collection_books.votes_count` (không ghi chéo từ `reviews`).
  3. **Search Index Sync:** `books` và `collections` khi tạo/sửa/xóa sẽ enqueue `contracts.SearchDocUpsertArgs` / `contracts.SearchDocDeleteArgs` trong cùng `pgx.Tx` → `search/worker` đồng bộ `search_documents`.
- **Transactional Enqueueing + Deduplication mẫu:**
  ```go
  err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
      qtx := s.queries.WithTx(tx)

      review, err := qtx.CreateReview(ctx, params)
      if err != nil {
          return err
      }

      _, err = s.river.InsertTx(ctx, tx, contracts.ReviewRatingChangedArgs{
          BookID: review.BookID,
      }, &river.InsertOpts{
          Queue: contracts.QueueRating,
          UniqueOpts: river.UniqueOpts{
              ByArgs:   true,
              ByPeriod: 5 * time.Second, // Gộp các review burst trên cùng 1 sách
          },
      })
      return err
  })
  ```

### 5.2. Kiến trúc Dual Binary (`cmd/api` vs `cmd/worker`)

| Khía cạnh | `cmd/api` (Insert-Only Mode) | `cmd/worker` (Full Worker Mode) |
|---|---|---|
| **River Client Init** | `river.NewClient(riverpgxv5.New(pool), &river.Config{})` — **KHÔNG truyền `Workers` và `Queues`**. Không gọi `Start()`. | `river.NewClient(riverpgxv5.New(pool), &river.Config{Workers: w, Queues: ...})` — gọi `Start(ctx)`. |
| **Chức năng** | Phục vụ HTTP requests, chỉ gọi `Insert` / `InsertTx`. | Chạy background workers cho các queues: `rating`, `search_index`, `default`. |
| **Scaling** | Scale theo RPS / CPU HTTP. | Scale độc lập theo độ sâu queue (`river_job`) và concurrency config (`MaxWorkers`). |
| **Idempotency** | N/A | **Bắt buộc 100% workers phải Idempotent** (có thể chạy lại an toàn khi retry hoặc at-least-once delivery). Ví dụ: recalculate từ DB state thay vì cộng/trừ delta `rating_count + 1`. |
| **Shutdown** | `httpServer.Shutdown` (15s) → `pool.Close()`. | `riverClient.Stop` (30s để drain in-flight jobs) → `pool.Close()`. |

---

## 6. API Contract Parity, Error Handling & Authentication

### 6.1. Chuẩn JSON Response Envelope & Pagination (`internal/platform/httpkit`)

Giữ nguyên 100% hợp đồng JSON đang chạy với frontend `web/`:

```go
package httpkit

type Response[T any] struct {
	Status  bool   `json:"status"`
	Code    int    `json:"code"`
	Data    T      `json:"data"`
	Message string `json:"message"`
}

type PaginationMeta struct {
	CurrentPage int   `json:"current_page"`
	TotalPages  int   `json:"total_pages"`
	TotalCount  int64 `json:"total_count"`
}

type PaginatedData[T any] struct {
	Items []T            `json:"items"`
	Meta  PaginationMeta `json:"meta"`
}
```

- **Quy tắc Pagination (`httpkit.ParsePagination(c)`):** `page` mặc định `1` (nếu `< 1` ép về `1`), `per_page` mặc định `20`, giới hạn trần `50` (khớp `[(params[:per_page] || 20).to_i, 50].min`).
- **Quy tắc Slice rỗng:** Luôn trả `"items": []`, không bao giờ trả `"items": null`.

### 6.2. Ánh xạ Route Map đầy đủ của `ob_v2`

| Module | Endpoints (`/api/v1/...`) | Auth Mode |
|---|---|---|
| **System** | `GET /up` (liveness), `GET /readyz` (readiness — DB ping) | Public |
| **`auth`** | `POST /api/v1/auth/oauth`, `POST /api/v1/auth/dev_login` *(chỉ non-prod)*, `GET /api/v1/auth/profile` | Public / `OptionalAuth` |
| **`books`** | `GET /api/v1/books`, `GET /api/v1/books/:slug`, `GET /api/v1/users/:slug/books` | Public |
| **`books`** | `POST /api/v1/my_books`, `PATCH /api/v1/my_books/:id`, `DELETE /api/v1/my_books/:id` | `RequireAuth` |
| **`reviews`** | `GET /api/v1/feeds`, `GET /api/v1/books/:slug/reviews` | Public (`OptionalAuth` nếu cần trạng thái voted) |
| **`reviews`** | `POST /api/v1/reviews`, `PATCH /api/v1/reviews/:id`, `DELETE /api/v1/reviews/:id`, `POST /api/v1/comments`, `DELETE /api/v1/comments/:id`, `POST /api/v1/votes/toggle` | `RequireAuth` |
| **`collections`** | `GET /api/v1/collections`, `GET /api/v1/collections/:slug` | Public |
| **`collections`** | `POST /api/v1/collections`, `POST /api/v1/collections/:slug/toggle_book` | `RequireAuth` |
| **`search`** | `GET /api/v1/search/books`, `GET /api/v1/search/autocomplete` | Public |

### 6.3. Centralized Error Handling (`internal/platform/apperr` + `httpkit.Error`)

- Phân tách **Domain Error** khỏi **HTTP Status**: tầng `service/` chỉ trả `apperr.AppError` hoặc wrap lỗi, không import `net/http` hay `gin`.
- Mapping chuẩn trong `httpkit.Error(c, err)`:

| `apperr.Kind` | HTTP Status | Hành vi Logging & Response |
|---|---|---|
| `KindBadRequest` | `400` | Không log error level; trả `{ status: false, code: 400, data: nil, message }`. |
| `KindUnauthorized` | `401` | Trả `{ status: false, code: 401, data: nil, message: "Bạn cần đăng nhập để tiếp tục" }`. |
| `KindForbidden` | `403` | Trả `{ status: false, code: 403, data: nil, message }`. |
| `KindNotFound` | `404` | Map `pgx.ErrNoRows` ở tầng `service/` sang `apperr.NotFound(...)` trước khi trả về. |
| `KindConflict` | `409` | Map Postgres unique violation (`pgconn.PgError.Code == "23505"`) sang `apperr.Conflict(...)`. |
| `KindValidation` | `422` | Dùng cho lỗi `c.ShouldBind*` (`go-playground/validator`) và business validation. |
| `KindInternal` / Unknown | `500` | **Log `slog.ErrorContext` kèm `request_id` & cause gốc**; trả client message chung (`"Đã có lỗi hệ thống, vui lòng thử lại sau"`), **tuyệt đối không leak SQL/stack trace**. |

### 6.4. Middleware Pipeline & Authentication

Thứ tự đăng ký bắt buộc trên Gin Engine (`gin.New()`, không dùng `gin.Default()`):
1. `middleware.RequestID()` — đọc `X-Request-ID` hoặc sinh UUID mới, gắn vào `ctx` & response header.
2. `middleware.Recovery(log)` — bắt panic, log stack trace bằng `slog`, trả `500` theo JSON envelope.
3. `middleware.SlogLogger(log)` — structured JSON log (`request_id`, `method`, `path`, `status`, `latency_ms`, `user_id`, `client_ip`), skip log spam cho `/up`.
4. `middleware.CORS(cfg.CORS)` — allowlist origin rõ ràng từ env.
5. `middleware.OptionalAuth(jwtVerifier)` / `middleware.RequireAuth(jwtVerifier)`:
   - Extract token theo đúng thứ tự của Rails `api_root.rb`: `Authorization: Bearer <token>`, fallback `X-Api-Token`.
   - Verify chữ ký & `exp` JWT (hỗ trợ algorithm allowlist rõ ràng, tránh alg-none attack), gắn `contracts.Actor{UserID, Role}` vào `c.Request.Context()`.
- **Cổng an toàn Dev Login:** `POST /api/v1/auth/dev_login` **chỉ được mount khi `cfg.AppEnv == "development" || cfg.AppEnv == "test"`**. Trên `staging`/`production`, route này không tồn tại (404).

---

## 7. Hạ tầng Production, Observability & Vận hành

### 7.1. Configuration Fail-Fast (`internal/config/config.go`)

Dùng `caarlos0/env/v11`. Mọi biến nhạy cảm bắt buộc có tag `,required` — **cấm tuyệt đối đặt `envDefault` cho secret/credential**:

```go
type Config struct {
	AppEnv         string        `env:"APP_ENV" envDefault:"development"`
	HTTPAddr       string        `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL    string        `env:"DATABASE_URL,required"`
	JWTSecret      string        `env:"JWT_SECRET,required"`
	JWTTTL         time.Duration `env:"JWT_TTL" envDefault:"168h"`
	AllowedOrigins []string      `env:"CORS_ALLOWED_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000"`
	SwaggerEnabled bool          `env:"SWAGGER_ENABLED" envDefault:"false"`

	// Database Pool Tuning (tách riêng cho cmd/api & cmd/worker)
	DBMaxConns        int32         `env:"DB_MAX_CONNS" envDefault:"25"`
	DBMinConns        int32         `env:"DB_MIN_CONNS" envDefault:"5"`
	DBMaxConnLifetime time.Duration `env:"DB_MAX_CONN_LIFETIME" envDefault:"30m"`
	DBMaxConnIdleTime time.Duration `env:"DB_MAX_CONN_IDLE_TIME" envDefault:"5m"`

	// OAuth Providers
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID,required"`
	FacebookAppID      string `env:"FACEBOOK_APP_ID"`
	FacebookAppSecret  string `env:"FACEBOOK_APP_SECRET"`
}
```

### 7.2. HTTP Server & DB Pool Hardening

- **`http.Server` Timeouts (chống Slowloris & leaked connections):**
  - `ReadHeaderTimeout: 5 * time.Second`
  - `ReadTimeout: 15 * time.Second`
  - `WriteTimeout: 30 * time.Second`
  - `IdleTimeout: 60 * time.Second`
  - `MaxHeaderBytes: 1 << 20` (1 MB)
- **`pgxpool` Budget:**
  - `cmd/api`: ưu tiên latency thấp (`MaxConns` theo công thức tổng pods × `DBMaxConns` < 70% `max_connections` của Postgres).
  - `cmd/worker`: `DBMaxConns` tương ứng `total_river_max_workers + 5` (dành headroom cho River leader election & maintenance).

### 7.3. Graceful Shutdown (Cả 2 Binary)

- Cả `cmd/api/main.go` và `cmd/worker/main.go` dùng `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`.
- Khi nhận tín hiệu dừng:
  - **`cmd/api`:** Ngừng nhận request mới → `srv.Shutdown(shutdownCtx)` (timeout 15s) → đóng `pgxpool`.
  - **`cmd/worker`:** `riverClient.Stop(shutdownCtx)` (timeout 30s, chờ in-flight jobs hoàn tất) → đóng `pgxpool`.

### 7.4. Observability (`log/slog`), Swagger & Local Dev

- **Logging:** Dùng `slog.NewJSONHandler(os.Stdout, ...)` trên staging/prod, `slog.NewTextHandler` ở local dev. Luôn dùng `slog.InfoContext(ctx, ...)` / `slog.ErrorContext(ctx, ...)` để tự động đính kèm `request_id` (API) hoặc `job_id`/`job_kind` (Worker).
- **Swagger (`swaggo/swag`):** Viết annotation tối giản ngay trên `handler/*_handler.go`, chạy `make swag` sinh `docs/`. Chỉ mount `/swagger/*any` khi `SWAGGER_ENABLED=true`.
- **Local Dev (`air` + `Makefile`):** Chạy `make dev-api` và `make dev-worker` song song trong 2 terminal (hoặc Docker Compose Postgres + Air).

---

## 8. Chiến lược Kiểm thử & Tự động hóa Chất lượng (Testing & CI Gates)

### 8.1. Testing Pyramid (`testing` + `testify` + `mockery`)

1. **Unit Tests (mặc định, không cần DB — `go test -race ./...`):**
   - **`service/`:** Inject mock `store/gen.Querier` (do `sqlc` tự sinh với `emit_interface: true`), mock `internal/contracts.*` (do `mockery` sinh), và in-memory fake `TxManager` / River inserter. Test đầy đủ happy path, authorization (`403`), not found (`404`), validation (`422`), và pagination edge cases.
   - **`handler/`:** Dùng `httptest.NewRecorder()` + `gin.SetMode(gin.TestMode)` + mock service interface để xác minh HTTP status, `binding` validation (`422`), và cấu trúc JSON envelope `{ status, code, data, message }`.
   - **`worker/`:** Test tính idempotent và xử lý lỗi retryable vs permanent (`river.JobCancel(err)`).
2. **Integration Tests (`//go:build integration` — chạy trên PostgreSQL thật):**
   - Dùng database test chuyên biệt (hoặc `testcontainers-go`), tự động chạy `goose up` + River migrations.
   - Test toàn bộ `sqlc` queries, unique constraints, FTS tiếng Việt (`tsvector` + `pg_trgm` + `unaccent`).
   - Test **River Transactional Enqueueing** với `rivertest.RequireInserted` và `rivertest.RequireNotInserted` (xác minh khi transaction rollback thì job KHÔNG được tạo).
   - Cô lập dữ liệu giữa các test case bằng transaction rollback hoặc `TRUNCATE ... CASCADE`.

### 8.2. Tự động Enforce Ranh giới Kiến trúc bằng `.golangci.yml` (`depguard`)

Không dựa vào code review bằng mắt để giữ ranh giới Modular Monolith — cấu hình `depguard` chặn vi phạm ngay lúc CI *(giả định module path trong `go.mod` là `ob_v2/api`; đồng bộ đúng module path khi khởi tạo `go mod init`)*:

```yaml
version: "2"
linters:
  enable:
    - depguard
    - errcheck
    - bodyclose
    - sqlclosecheck
    - contextcheck
    - gocritic
    - revive
  settings:
    depguard:
      rules:
        no-cross-module-auth:
          files: ["**/internal/modules/auth/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/books"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/reviews"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/collections"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/search"
              desc: "Use internal/contracts or River events instead of importing another module"
        no-cross-module-books:
          files: ["**/internal/modules/books/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/auth"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/reviews"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/collections"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/search"
              desc: "Use internal/contracts or River events instead of importing another module"
        no-cross-module-reviews:
          files: ["**/internal/modules/reviews/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/auth"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/books"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/collections"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/search"
              desc: "Use internal/contracts or River events instead of importing another module"
        no-cross-module-collections:
          files: ["**/internal/modules/collections/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/auth"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/books"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/reviews"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/search"
              desc: "Use internal/contracts or River events instead of importing another module"
        no-cross-module-search:
          files: ["**/internal/modules/search/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/auth"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/books"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/reviews"
              desc: "Use internal/contracts or River events instead of importing another module"
            - pkg: "ob_v2/api/internal/modules/collections"
              desc: "Use internal/contracts or River events instead of importing another module"
        handler-no-direct-store:
          files: ["**/internal/modules/*/handler/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules/*/store"
              desc: "Handlers must delegate to service layer, never call sqlc store directly"
            - pkg: "github.com/jackc/pgx/v5/pgxpool"
              desc: "Handlers must not access pgxpool directly"
        platform-no-modules:
          files: ["**/internal/platform/**"]
          deny:
            - pkg: "ob_v2/api/internal/modules"
              desc: "Platform packages must remain domain-agnostic"
        api-binary-no-workers:
          files: ["**/cmd/api/**", "**/internal/app/api.go"]
          deny:
            - pkg: "ob_v2/api/internal/modules/*/worker"
              desc: "cmd/api runs River in Insert-Only mode and must not import workers"
```

### 8.3. CI Quality Gate Bắt buộc

Mọi Pull Request phải vượt qua đủ 5 bước:
1. `sqlc vet` && `sqlc generate && git diff --exit-code internal/modules/*/store/gen` (đảm bảo SQL hợp lệ & không quên gen code).
2. `golangci-lint run ./...` (bao gồm `depguard` boundaries).
3. `go test -race -count=1 ./...` (Unit tests).
4. `go test -race -tags=integration -count=1 ./...` (Integration tests với Postgres thật).
5. `govulncheck ./...` (kiểm tra lỗ hổng bảo mật trong dependencies).

---

## 9. Luật Cấm Tuyệt Đối (Forbidden Rules — Dành cho Team & AI Coding Agent)

Đối chiếu và nâng cấp trực tiếp từ phần `Forbidden` của `ror-architecture.md`:

- ❌ **Business logic trực tiếp trong Gin `handler/`** — Handler chỉ được bind/validate input, gọi 1 dòng sang `service/`, và format response DTO.
- ❌ **Gọi trực tiếp `store/gen` (`sqlc`) hoặc `pgxpool` từ `handler/`** — Luôn bắt buộc đi qua `service/`.
- ❌ **Tạo service wrapper pass-through 1-1 dư thừa** — Nếu logic không tái sử dụng cho ≥ 2 use cases, viết thẳng trong file `service/<use_case>.go`.
- ❌ **Serialize trực tiếp `sqlc` DB struct ra JSON HTTP response** — Phải map tường minh sang `handler/dto.go` (`emit_json_tags: false` enforce quy tắc này).
- ❌ **Module A import bất kỳ package nội bộ nào của Module B** — Chỉ giao tiếp qua `internal/contracts` (sync) hoặc `River` jobs (async).
- ❌ **Cross-module SQL JOIN hoặc ghi chéo bảng thuộc sở hữu của module khác** — Ví dụ `reviews` cấm tuyệt đối `UPDATE books`; phải dùng `ReviewRatingChangedArgs` để `books/worker` tự cập nhật.
- ❌ **N+1 lookup xuyên module** — Khi hydrate danh sách (Feed, Reviews, Collections, Books), bắt buộc dùng batch contract (`GetByIDs(ctx, ids)`), cấm gọi `GetByID` trong vòng `for`.
- ❌ **Enqueue River job ngoài `pgx.Tx` cho các state-change bắt buộc nhất quán** — Phải dùng `river.InsertTx(ctx, tx, ...)` trong cùng `TxManager.WithTx`.
- ❌ **Đăng ký River `Workers` / `Queues` trong `cmd/api`**, hoặc **mount `POST /api/v1/auth/dev_login` trên `production`**.
- ❌ **Dùng `context.Background()` / `context.TODO()` bên trong request hoặc worker handler** — Luôn propagate `ctx` xuyên suốt HTTP → Service → `sqlc` → River để đảm bảo cancel/timeout & log tracing.
- ❌ **Nuốt lỗi (`_ = err`) hoặc leak raw `pgx`/`sql` error ra HTTP response** — Mọi lỗi phải được xử lý tường minh qua `apperr` & `httpkit.Error`.
- ❌ **Hardcode hoặc đặt fallback default cho secrets/credentials** (`JWT_SECRET`, `DATABASE_URL`, OAuth client secret) trong code, struct tag, hay tài liệu.

---

## 10. Lộ trình Triển khai Khuyến nghị (Incremental Migration Order)

Triển khai tuần tự theo chiều phụ thuộc từ dưới lên, mỗi giai đoạn đều có đủ unit + integration tests và đối chiếu contract với `web/`:

1. **Giai đoạn 0 — Foundation & Platform:** Bootstrap `go.mod`, `cmd/api`, `cmd/worker`, `internal/config`, `internal/platform/*` (`db`, `queue`, `httpkit`, `apperr`, `middleware`, `logger`, `sanitizer`), `migrations/` (extensions + River), `sqlc.yaml`, `.golangci.yml`, `Makefile`, `/up` & `/readyz`.
2. **Giai đoạn 1 — Module `auth`:** Migration `users` & `oauth_accounts`, JWT + OAuth verifier (`google_oauth2`, `facebook`), endpoints `/api/v1/auth/*`, `contracts.UserReader`.
3. **Giai đoạn 2 — Module `books`:** Migration `books`, `book_attachments`, `user_books`; Catalog + Detail + Personal library CRUD (`/books`, `/users/:slug/books`, `/my_books`), `contracts.BookReader`.
4. **Giai đoạn 3 — Module `collections`:** Migration `collections`, `collection_books`; List/Detail/Create/Toggle book (`/collections/*`), `contracts.CollectionReader`.
5. **Giai đoạn 4 — Module `reviews` + Rating Worker:** Migration `reviews`, `comments`, `votes`; Feeds, Book reviews, Upsert/Delete review, Comments, Toggle vote; nối River Transactional Enqueueing `ReviewRatingChangedArgs` → `books/worker/recalculate_rating_worker.go`.
6. **Giai đoạn 5 — Module `search` + Search Sync Worker:** Migration `search_documents` (`tsvector` + `pg_trgm` + `unaccent`); `search/worker` đồng bộ từ `books` & `collections`; endpoints `/search/books`, `/search/autocomplete`.
7. **Giai đoạn 6 — Data Migration & Cutover:** Viết Go/SQL backfill tool chuyển dữ liệu từ legacy Postgres (`api_rails`) sang schema chuẩn hóa mới, chạy contract verification test với `web/`, sau đó cutover traffic.
