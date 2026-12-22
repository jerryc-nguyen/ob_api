# Go API Local Development Guide (`ob_v2/ob_api`)

Hướng dẫn chạy local dev server (`cmd/api` port `3001`), background worker (`cmd/worker`), database migrations, kiểm thử, và backfill cho backend Go trong repo `/Users/nhan/learning/ob_v2/ob_api`.

---

## 1. Yêu cầu môi trường

- **Go** `1.27.4` (theo `go.mod`)
- **PostgreSQL** đang chạy ở `127.0.0.1:5432`
- *(Tùy chọn cho `Makefile`)*: `air` (hot-reload API), `goose`, `sqlc`, `golangci-lint`
- Tạo sẵn database local (nếu chưa có):
  ```bash
  createdb -h 127.0.0.1 -U postgres ob_v2_dev
  createdb -h 127.0.0.1 -U postgres ob_v2_test
  ```

---

## 2. Cấu hình `.env` & YAML Settings

Hệ thống config (`internal/config/config.go`) tách biệt **secrets/env** (đọc từ `.env` / biến môi trường) và **app settings** (đọc bằng `koanf` từ `config/settings.yml` → `config/settings/<APP_ENV>.yml` → `config/settings.local.yml`):

1. Copy file mẫu [.env.example](./.env.example):
   ```bash
   cd /Users/nhan/learning/ob_v2/ob_api
   cp .env.example .env
   ```

2. Mở `.env` và điền các biến secret/env cần thiết (file `.env` đã được `.gitignore` chặn, không bao giờ commit lên git):
   - `APP_ENV=development`
   - `DATABASE_URL=postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_dev?sslmode=disable` *(bắt buộc)*
   - `JWT_SECRET=<your-local-jwt-secret>` *(bắt buộc — có thể sinh nhanh bằng `openssl rand -hex 32`)*
   - `GOOGLE_CLIENT_ID=<your-google-client-id>` *(bắt buộc)*
   - `FACEBOOK_APP_ID` / `FACEBOOK_APP_SECRET` *(tùy chọn)*

3. Các cấu hình không nhạy cảm (`http_addr`, `cors_allowed_origins`, `logging.level`, `db.*`, `auth.jwt_ttl`) được cấu hình trong:
   - [config/settings.yml](./config/settings.yml) (mặc định chung)
   - [config/settings/development.yml](./config/settings/development.yml) (mặc định cho dev: `server.http_addr: ':3001'`, `logging.level: 'debug'`, `logging.devlog.log_file: 'log/development.log'`)
   - `config/settings.local.yml` *(tùy chọn, đã được `.gitignore` — dùng để override cấu hình local mà không sửa file tracked)*

---

## 3. Chạy Database Migrations (lần đầu hoặc khi có migration mới)

```bash
cd /Users/nhan/learning/ob_v2/ob_api

# Cách 1: Dùng Makefile (nếu đã cài sẵn goose CLI)
make migrate-up

# Cách 2: Chạy trực tiếp bằng go run (không cần cài goose global)
set -a && source .env && set +a
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations postgres "$DATABASE_URL" up
go run ./cmd/migrate up
```

Rollback migration gần nhất (khi cần):
```bash
make migrate-down
```

---

## 4. Start Dev Server (API Port `3001` + Worker)

Mở **2 terminal** song song trong thư mục `/Users/nhan/learning/ob_v2/ob_api`:

### Terminal 1 — HTTP API Server (`cmd/api` trên port `3001`)
```bash
cd /Users/nhan/learning/ob_v2/ob_api
go run ./cmd/api
```
*(Port `:3001` đã được cấu hình sẵn trong `config/settings/development.yml`. Nếu đã cài `air`, dùng `make dev-api` để hot-reload).*

Kiểm tra server đã sẵn sàng:
```bash
curl http://127.0.0.1:3001/up
curl http://127.0.0.1:3001/readyz
```

> **Debug Logging:** Ở môi trường `development`, `pkg/devlog` tự động bật HTTP + SQL logging ra stdout và file `log/development.log`. Xem chi tiết tại [docs/guide/debug-logging.md](./docs/guide/debug-logging.md).

### Terminal 2 — Background Worker (`cmd/worker` chạy River queues)
```bash
cd /Users/nhan/learning/ob_v2/ob_api
go run ./cmd/worker
```
*(Hoặc `make dev-worker` — xử lý các River queues: `default`, `rating`, `search_index` gồm tính lại `rating_average`/`rating_count`, sync `collection_books.votes_count`, và cập nhật/xóa `search_documents`).*

---

## 5. Kiểm thử, Lint & Codegen

```bash
cd /Users/nhan/learning/ob_v2/ob_api

# Unit tests (hoặc: make test)
go test -race -count=1 ./...

# Integration tests trên DB test (hoặc: make test-integration)
go test -race -tags=integration -count=1 ./...

# Static check & Lint
go vet ./...
make lint   # chạy golangci-lint run ./...

# Sinh lại sqlc sau khi sửa *.sql trong internal/modules/*/store/queries/
make sqlc   # hoặc:
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 vet && \
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 generate
```

---

## 6. Data Backfill từ DB Rails cũ (tùy chọn)

Khi cần nạp dữ liệu từ DB Rails cũ sang DB Go mới (100% read-only trên DB nguồn):

```bash
cd /Users/nhan/learning/ob_v2/ob_api

# Dry-run kiểm tra số lượng
SOURCE_DATABASE_URL="<rails-postgres-url>" \
TARGET_DATABASE_URL="<go-postgres-url>" \
go run ./cmd/backfill --dry-run

# Chạy backfill thật (tùy chọn --batch-size, mặc định 1000)
SOURCE_DATABASE_URL="<rails-postgres-url>" \
TARGET_DATABASE_URL="<go-postgres-url>" \
go run ./cmd/backfill
```
