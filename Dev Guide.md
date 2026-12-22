# Go API Local Development Guide (`ob_v2/api`)

Hướng dẫn chạy local dev server (`cmd/api` port `3001`), background worker (`cmd/worker`), database migrations, và test cho backend Go.

---

## 1. Yêu cầu môi trường

- **Go** `1.24+` (đã test trên `1.27.4`)
- **PostgreSQL** đang chạy ở `127.0.0.1:5432`
- Tạo sẵn database local (nếu chưa có):
  ```bash
  createdb -h 127.0.0.1 -U postgres ob_v2_dev
  createdb -h 127.0.0.1 -U postgres ob_v2_test
  ```

---

## 2. Cấu hình `.env`

Copy từ file mẫu [.env.example](../.env.example):

```bash
cd /Users/nhan/learning/ob_v2/api
cp .env.example .env
```

Mở `.env` và điền các giá trị local của bạn (file `.env` đã được `.gitignore` chặn, không bao giờ commit lên git):

- `APP_ENV=development`
- `HTTP_ADDR=:3001`
- `DATABASE_URL=postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_dev?sslmode=disable`
- `JWT_SECRET=<your-local-jwt-secret>` *(có thể sinh nhanh bằng `openssl rand -hex 32`)*
- `GOOGLE_CLIENT_ID=<your-google-client-id>`
- `CORS_ALLOWED_ORIGINS=http://localhost:3000`

---

## 3. Chạy Database Migrations (lần đầu hoặc khi có migration mới)

```bash
cd /Users/nhan/learning/ob_v2/api

# 1. App schema migrations (goose)
go run github.com/pressly/goose/v3/cmd/goose@v3.24.1 -dir migrations postgres "$DATABASE_URL" up

# 2. River queue tables (river_job, river_leader, ...)
go run ./cmd/migrate up
```

---

## 4. Start Dev Server (API Port `3001` + Worker)

Mở **2 terminal** song song trong thư mục `/Users/nhan/learning/ob_v2/api`:

### Terminal 1 — HTTP API Server (`cmd/api` trên port `3001`)
```bash
cd /Users/nhan/learning/ob_v2/api
HTTP_ADDR=:3001 go run ./cmd/api
```
*(Nếu đã set `HTTP_ADDR=:3001` trong `.env`, chỉ cần `go run ./cmd/api`. Nếu đã cài `air`, dùng `make dev-api` để hot-reload).*

Kiểm tra server đã sẵn sàng:
```bash
curl http://127.0.0.1:3001/up
curl http://127.0.0.1:3001/readyz
```

### Terminal 2 — Background Worker (`cmd/worker` chạy River queues)
```bash
cd /Users/nhan/learning/ob_v2/api
go run ./cmd/worker
```
*(Hoặc `make dev-worker` — xử lý async jobs: tính lại `rating_average`/`rating_count`, sync `collection_books.votes_count`, và cập nhật `search_documents`).*

---

## 5. Kiểm thử & Codegen

```bash
cd /Users/nhan/learning/ob_v2/api

# Unit tests
go test -race -count=1 ./...

# Integration tests (chạy trên DB test)
go test -race -tags=integration -count=1 ./...

# Static check
go vet ./...

# Sinh lại sqlc sau khi sửa *.sql trong store/queries/
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 vet && \
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.28.0 generate
```

---

## 6. Data Backfill từ DB Rails cũ (tùy chọn)

Khi cần nạp dữ liệu từ DB Rails cũ sang DB Go mới (100% read-only trên DB nguồn):

```bash
cd /Users/nhan/learning/ob_v2/api

# Dry-run kiểm tra số lượng
SOURCE_DATABASE_URL="<rails-postgres-url>" \
TARGET_DATABASE_URL="<go-postgres-url>" \
go run ./cmd/backfill --dry-run

# Chạy backfill thật
SOURCE_DATABASE_URL="<rails-postgres-url>" \
TARGET_DATABASE_URL="<go-postgres-url>" \
go run ./cmd/backfill
```
