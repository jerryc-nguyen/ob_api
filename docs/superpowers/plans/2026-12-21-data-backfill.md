# Data Backfill Tool Implementation Plan

**Goal:** Build `cmd/backfill` and `internal/backfill` to migrate legacy `api_rails` Postgres data into the normalized Go schema, verify with unit tests, and run against `obook_prod_27_06_2022` -> `ob_v2_dev`.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-data-backfill-design.md`

---

### Task 1: Pure Mapping Helpers (`internal/backfill/mapper.go` + `mapper_test.go`, TDD)
- Write failing tests for `MapUserRole`, `MapCollectionType`, `MapVotableType`, `ClampVoteStar`, `NormalizeEmail`, `EnsureUniqueSlug`.
- Implement `internal/backfill/mapper.go` and verify `go test -race ./internal/backfill/...` passes.

### Task 2: 7-Step Backfill Runner (`internal/backfill/runner.go` + `cmd/backfill/main.go`)
- Implement `Runner` with `--dry-run` and `--batch-size`, executing all 7 steps cleanly.
- Build and run `--dry-run`, then execute real backfill from `obook_prod_27_06_2022` -> `ob_v2_dev` and verify row counts!

### Task 3: Full Verification & Commit
- Run `go build ./... && go vet ./... && go test -race -count=1 ./...` and commit cleanly.
