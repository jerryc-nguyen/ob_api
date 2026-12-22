# `collections` Module Implementation Plan

**Goal:** Implement the `collections` bounded context and wire `contracts.CollectionReader` into `books`.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-collections-module-design.md`

---

### Task 1: Migration, `sqlc.yaml`, `depguard`, & `contracts/collections.go`
- Create `migrations/00004_create_collections_tables.sql` and run `goose up` on `ob_v2_dev` & `ob_v2_test`.
- Add `collections` to `sqlc.yaml` and `no-cross-module-collections` to `.golangci.yml`.
- Create `internal/contracts/collections.go` (`CollectionSummary`, `CollectionReader`).

### Task 2: `collections` Store (`sqlc` Queries + Integration Test)
- Create `internal/modules/collections/store/queries/collections.sql` and `collection_books.sql`.
- Run `sqlc vet && sqlc generate`.
- Write and run `internal/modules/collections/store/integration_test.go` (`//go:build integration`).

### Task 3: `collections` Service & `public.go` (TDD)
- Write failing unit tests in `internal/modules/collections/service/service_test.go`.
- Implement `errors.go`, `service/*`, and `public.go`.
- Verify `go test -race ./internal/modules/collections/service/...` passes.

### Task 4: `collections` Handlers, `books` Wiring, & E2E Tests (TDD)
- Write failing handler tests in `internal/modules/collections/handler/collection_handler_test.go`.
- Implement `handler/*`, `module.go`, wire `CollectionReader` into `books`, wire `collections` in `internal/app/api.go`, and add E2E test in `internal/app/api_integration_test.go`.
- Run `go build ./... && go vet ./... && go test -race -count=1 ./... && go test -race -tags=integration -count=1 ./...` and commit cleanly.
