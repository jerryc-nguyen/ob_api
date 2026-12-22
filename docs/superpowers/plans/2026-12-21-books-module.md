# `books` Module Implementation Plan

**Goal:** Implement the `books` bounded context (`/api/v1/books`, `/api/v1/users/:slug/books`, `/api/v1/my_books`) in `/Users/nhan/learning/ob_v2/api` with clean normalized schema, `sqlc` store, `contracts.BookReader`, unit tests, and Postgres integration tests.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-books-module-design.md`

---

### Task 1: Schema Migration, `sqlc.yaml`, `depguard`, & Contracts
- Create `migrations/00003_create_books_tables.sql` and run `goose up` on `ob_v2_dev` & `ob_v2_test`.
- Add `books` entry to `sqlc.yaml` and `no-cross-module-books` to `.golangci.yml`.
- Extend `contracts.UserSummary` in `internal/contracts/auth.go` and update `internal/modules/auth/public.go`.
- Create `internal/contracts/books.go` (`BookSummary`, `BookReader`).

### Task 2: `books` Store (`sqlc` Queries + Integration Test)
- Create `internal/modules/books/store/queries/books.sql` and `user_books.sql`.
- Run `sqlc vet && sqlc generate`.
- Write and run `internal/modules/books/store/integration_test.go` (`//go:build integration`).

### Task 3: `books` Service & `public.go` (TDD)
- Write failing unit tests in `internal/modules/books/service/service_test.go` covering `ListBooks` (filters + pagination), `GetBookDetail` (slug/product_key/id + 404), `ListUserBooks` (slug/id + 404), `AddMyBook` (existing catalog, duplicate 200, new book 201, empty name 422), `UpdateMyBook` (403, 404, 200), `DeleteMyBook` (403, 404, 200).
- Implement `errors.go`, `service/*`, and `public.go`.
- Verify `go test -race ./internal/modules/books/service/...` passes.

### Task 4: `books` Handler, `module.go`, `app/api.go` Wiring & E2E Integration Test (TDD)
- Write failing handler tests in `internal/modules/books/handler/book_handler_test.go`.
- Implement `handler/dto.go`, `handler/book_handler.go`, `handler/my_book_handler.go`, `handler/routes.go`, `module.go`, and wire `books` in `internal/app/api.go`.
- Add `books` E2E test in `internal/app/api_integration_test.go`.
- Run `go build ./...`, `go vet ./...`, `go test -race -count=1 ./...`, `go test -race -tags=integration -count=1 ./...`, and commit cleanly.
