# `search` Module & Sync Worker Implementation Plan

**Goal:** Implement `search` module, `search_documents` migration, Vietnamese text normalizer, River sync workers, and transactional publishers in `books` & `collections`.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-search-module-design.md`

---

### Task 1: Migration, `sqlc.yaml`, `depguard`, & River Events
- Create `migrations/00006_create_search_documents.sql` and run `goose up` on `ob_v2_dev` & `ob_v2_test`.
- Add `search` to `sqlc.yaml` and `no-cross-module-search` to `.golangci.yml`.
- Add `SearchDocUpsertArgs` & `SearchDocDeleteArgs` to `internal/contracts/events.go`.

### Task 2: `search` Store (`sqlc` Queries + Integration Test)
- Create `internal/modules/search/store/queries/search_documents.sql`.
- Run `sqlc vet && sqlc generate`.
- Write and run `internal/modules/search/store/integration_test.go` (`//go:build integration`).

### Task 3: `search` Service, Normalizer, & Sync Worker (TDD)
- Implement `search/service/normalizer.go`, `search/service/service.go`, `search_books.go`, `autocomplete.go`, and `search/worker/sync_document_worker.go`.
- Write unit tests for normalizer, `search/service`, and `search/worker`.

### Task 4: `search` Handlers, Publishers in `books`/`collections`, `app/api.go` & `app/worker.go` Wiring, & E2E Tests
- Implement `search/handler/*`, `search/module.go`.
- Wire `riverClient` into `books` & `collections` for transactional `SearchDocUpsertArgs` enqueueing.
- Wire `search` routes in `internal/app/api.go` and `search/worker` in `internal/app/worker.go`.
- Add E2E & `rivertest` integration tests in `internal/app/api_integration_test.go`.
- Run `go build ./... && go vet ./... && go test -race -count=1 ./... && go test -race -tags=integration -count=1 ./...` and commit cleanly.
