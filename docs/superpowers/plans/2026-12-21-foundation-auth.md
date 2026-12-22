# Foundation & `auth` Module Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Bootstrap the `/Users/nhan/learning/ob_v2/api` Go Modular Monolith foundation and implement the `auth` module (`/api/v1/auth/oauth`, `/api/v1/auth/dev_login`, `/api/v1/auth/profile`) with 100% API contract parity for `web/`.

**Architecture:** Pragmatic Vertical-Slice Modular Monolith using Gin (`cmd/api` with River Insert-Only), River Full Worker (`cmd/worker`), `pgx/v5` + `sqlc` (multi-package with `emit_json_tags: false`), and `goose` migrations on isolated local Postgres databases (`ob_v2_dev`, `ob_v2_test`).

**Tech Stack:** Go 1.24+, `gin-gonic/gin`, `jackc/pgx/v5`, `sqlc`, `pressly/goose/v3`, `riverqueue/river`, `caarlos0/env/v11`, `golang-jwt/jwt/v5`, `microcosm-cc/bluemonday`, `stretchr/testify`, `golangci-lint` (`depguard`).

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-21-foundation-auth-design.md`

## Global Constraints

- Module path: `ob_v2/api` in `/Users/nhan/learning/ob_v2/api/go.mod`.
- No hardcoded or fallback default values for secrets (`DATABASE_URL`, `JWT_SECRET`, `GOOGLE_CLIENT_ID`).
- `sqlc.yaml` must set `emit_json_tags: false`, `emit_interface: true`, `emit_empty_slices: true`, `emit_pointers_for_null_types: true`.
- `handler/` must never import `store/` or `pgxpool`; `internal/platform/` must never import `internal/modules/`; `cmd/api` and `internal/app/api.go` must never import `worker/` packages.
- `POST /api/v1/auth/dev_login` must only be mounted when `AppEnv == "development" || AppEnv == "test"`.
- `ensure_default_shelves!` is omitted from `auth` in Batch 1.
- Never run `git commit` or `git push` autonomously.

## Review Focus

- Missing or malformed `Authorization: Bearer` / `X-Api-Token` header or `alg: none` JWT must fail closed (`401` on `RequireAuth` and `GET /api/v1/auth/profile`, no actor on `OptionalAuth`).
- OAuth login with an existing user email (case-insensitive) but new `(provider, uid)` must link `oauth_accounts` to the existing user without creating a duplicate `users` row or hitting a `23505` unique violation.
- OAuth login with empty email (e.g., Facebook account without email permission) must not collide on `idx_users_lower_email` (`WHERE email <> ''`).
- `POST /api/v1/auth/dev_login` in `production` or `staging` `AppEnv` must return `404` (route not mounted).
- Unhandled `pgx.ErrNoRows` or `sql` errors must map to `apperr.NotFound` (`404`) / `401` or `500` generic message without leaking SQL details to HTTP clients.

---

### Task 1: Project Bootstrap, Config, Tooling & Migrations

**Files:**
- Create: `go.mod`, `.env.example`, `Makefile`, `sqlc.yaml`, `.golangci.yml`, `.mockery.yaml`, `.air.toml`
- Create: `internal/config/config.go`, `internal/config/config_test.go`
- Create: `migrations/00001_enable_extensions.sql`, `migrations/00002_create_users_and_oauth_accounts.sql`
- Create: `cmd/migrate/main.go`

**Interfaces:**
- Produces: `config.Load() (Config, error)`, `config.Config` struct (`AppEnv`, `HTTPAddr`, `DatabaseURL`, `JWTSecret`, `JWTTTL`, `AllowedOrigins`, `SwaggerEnabled`, `DBMaxConns`, `DBMinConns`, `DBMaxConnLifetime`, `DBMaxConnIdleTime`, `GoogleClientID`, `FacebookAppID`, `FacebookAppSecret`).

- [ ] **Step 1: Write failing config tests**
  In `internal/config/config_test.go`:
  - `TestLoad_FailsWhenRequiredVarsMissing`: unset `DATABASE_URL`, `JWT_SECRET`, `GOOGLE_CLIENT_ID` -> `config.Load()` returns error.
  - `TestLoad_SucceedsWithDefaults`: set required vars -> defaults `AppEnv=="development"`, `HTTPAddr==":8080"`, `JWTTTL==720*time.Hour`, `DBMaxConns==25`.
- [ ] **Step 2: Run test to verify it fails**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test ./internal/config/...`
  Expected: FAIL (`go.mod` / `internal/config` missing).
- [ ] **Step 3: Initialize `go.mod`, tooling configs, and `internal/config/config.go`**
  - Run `go mod init ob_v2/api` and install dependencies (`gin-gonic/gin`, `jackc/pgx/v5`, `riverqueue/river`, `riverqueue/river/riverdriver/riverpgxv5`, `caarlos0/env/v11`, `joho/godotenv`, `golang-jwt/jwt/v5`, `microcosm-cc/bluemonday`, `stretchr/testify`).
  - Implement `config.Load() (Config, error)` in `internal/config/config.go` (no `envDefault` on secrets).
  - Create `sqlc.yaml` (auth package), `.golangci.yml` (all `depguard` rules for `ob_v2/api`), `.mockery.yaml`, `.air.toml`, `.env.example`, `Makefile` (`dev-api`, `dev-worker`, `migrate-up`, `migrate-down`, `sqlc`, `lint`, `test`, `test-integration`).
  - Create `migrations/00001_enable_extensions.sql` and `migrations/00002_create_users_and_oauth_accounts.sql`.
  - Create `cmd/migrate/main.go` using `rivermigrate.New(riverpgxv5.New(pool), nil)` for River `up`/`down`.
- [ ] **Step 4: Run config tests and verify migrations/sqlc**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race ./internal/config/...`
  Expected: PASS.

---

### Task 2: Platform Layer (`apperr`, `db`, `logger`, `sanitizer`, `queue`)

**Files:**
- Create: `internal/platform/apperr/error.go`, `internal/platform/apperr/error_test.go`
- Create: `internal/platform/db/pool.go`, `internal/platform/db/tx.go`, `internal/platform/db/errors.go`
- Create: `internal/platform/logger/logger.go`
- Create: `internal/platform/sanitizer/sanitizer.go`
- Create: `internal/platform/queue/river.go`

**Interfaces:**
- Produces:
  - `apperr.Kind` (`BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `Validation`, `Internal`), `apperr.AppError`, `apperr.As(err) (*AppError, bool)`
  - `db.NewPool(ctx, cfg) (*pgxpool.Pool, error)`, `db.TxManager` (`WithTx(ctx, func(ctx, tx pgx.Tx) error) error`), `db.NewTxManager(pool)`, `db.IsUniqueViolation(err) bool`
  - `logger.New(appEnv string) *slog.Logger`, `logger.WithRequestID(ctx, id)`, `logger.WithUserID(ctx, id)`
  - `sanitizer.New() *Sanitizer` (`CleanUGC(string) string`, `StripAll(string) string`)
  - `queue.NewInsertOnlyClient(pool) (*river.Client[pgx.Tx], error)`, `queue.NewWorkerClient(pool, workers, queues) (*river.Client[pgx.Tx], error)`

- [ ] **Step 1: Write failing tests for `apperr` and `sanitizer`**
  - `TestAppError_WrapAndAs`: verify `apperr.NotFound("not found", pgx.ErrNoRows)` unwraps and matches `KindNotFound`.
  - `TestSanitizer_StripsScriptTags`: verify `<script>alert(1)</script><p>ok</p>` strips `<script>`.
- [ ] **Step 2: Run tests to verify they fail**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test ./internal/platform/apperr/... ./internal/platform/sanitizer/...`
  Expected: FAIL.
- [ ] **Step 3: Implement `apperr`, `db`, `logger`, `sanitizer`, `queue`**
  - Implement `PgxTxManager.WithTx` with panic-safe rollback.
  - Implement `NewInsertOnlyClient` without `Workers` or `Queues`.
- [ ] **Step 4: Run tests to verify they pass**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race ./internal/platform/...`
  Expected: PASS.

---

### Task 3: HTTP Platform (`httpkit`, `middleware`) & `contracts`

**Files:**
- Create: `internal/contracts/auth.go`, `internal/contracts/events.go`
- Create: `internal/platform/httpkit/response.go`, `internal/platform/httpkit/pagination.go`, `internal/platform/httpkit/response_test.go`, `internal/platform/httpkit/pagination_test.go`
- Create: `internal/platform/middleware/request_id.go`, `internal/platform/middleware/recovery.go`, `internal/platform/middleware/slog_logger.go`, `internal/platform/middleware/cors.go`, `internal/platform/middleware/auth.go`, `internal/platform/middleware/auth_test.go`

**Interfaces:**
- Produces:
  - `contracts.Actor{UserID int64, Role string}`, `contracts.WithActor(ctx, actor)`, `contracts.ActorFromContext(ctx)`
  - `contracts.UserSummary`, `contracts.UserReader` (`GetByID`, `GetByIDs`, `GetBySlug`)
  - `contracts.TokenVerifier` (`Verify(token string) (contracts.Actor, error)`)
  - `httpkit.OK(c, data, msg)`, `httpkit.Created(c, data, msg)`, `httpkit.Error(c, err)`, `httpkit.ParsePagination(c)`
  - `middleware.RequestID()`, `middleware.Recovery(log)`, `middleware.SlogLogger(log)`, `middleware.CORS(origins)`, `middleware.OptionalAuth(verifier)`, `middleware.RequireAuth(verifier)`

- [ ] **Step 1: Write failing tests for `httpkit` & `middleware`**
  - `TestParsePagination`: defaults (`page=1, per_page=20`), `page<1` clamped to `1`, `per_page>50` clamped to `50`.
  - `TestError_MapsKindsAndHidesInternal`: `NotFound`->404, `Conflict`->409, `Validation`->422, `Internal`/unknown->500 with generic message (no raw SQL/err leak).
  - `TestAuthMiddleware`: `Authorization: Bearer <t>`, fallback `X-Api-Token`, missing/invalid token returns `401` `{ status: false, code: 401, data: nil, message: "Bạn cần đăng nhập để tiếp tục" }` on `RequireAuth` and continues without actor on `OptionalAuth`.
- [ ] **Step 2: Run tests to verify they fail**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test ./internal/platform/httpkit/... ./internal/platform/middleware/...`
  Expected: FAIL.
- [ ] **Step 3: Implement `contracts`, `httpkit`, and `middleware`**
- [ ] **Step 4: Run tests to verify they pass**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race ./internal/contracts/... ./internal/platform/...`
  Expected: PASS.

---

### Task 4: `auth` Store (`sqlc` Queries + Integration Test)

**Files:**
- Create: `internal/modules/auth/store/queries/users.sql`, `internal/modules/auth/store/queries/oauth_accounts.sql`
- Generate: `internal/modules/auth/store/gen/*`
- Create: `internal/modules/auth/store/integration_test.go`

**Interfaces:**
- Produces: `gen.Querier`, `gen.New(db)`, `gen.User`, `gen.OauthAccount` with queries:
  - `GetUserByID`, `GetUsersByIDs` (`ANY($1::bigint[])`), `GetUserBySlug`, `GetUserByLowerEmail`, `CreateUser`, `TouchUserSignIn`
  - `GetOAuthAccountByProviderUID`, `CreateOAuthAccount`

- [ ] **Step 1: Write SQL queries in `users.sql` and `oauth_accounts.sql` and generate `sqlc`**
  Run: `cd /Users/nhan/learning/ob_v2/api && sqlc vet && sqlc generate`
  Expected: Generates `internal/modules/auth/store/gen/` with `emit_json_tags: false` and `emit_interface: true`.
- [ ] **Step 2: Write integration test (`//go:build integration`)**
  In `internal/modules/auth/store/integration_test.go`:
  - `TestUsersAndOAuthStore`: verifies `CreateUser`, `CreateOAuthAccount`, `GetOAuthAccountByProviderUID`, `GetUserByLowerEmail` (case-insensitive), empty email partial index (two users with `""` email succeed), `GetUsersByIDs` batch lookup.
- [ ] **Step 3: Run integration test against `ob_v2_test`**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race -tags=integration ./internal/modules/auth/store/...`
  Expected: PASS.

---

### Task 5: `auth` Service (`jwt`, `oauth_verifier`, `oauth_login`, `dev_login`, `profile`, `slug`) & `public.go`

**Files:**
- Create: `internal/modules/auth/errors.go`
- Create: `internal/modules/auth/service/service.go`, `jwt.go`, `oauth_verifier.go`, `oauth_login.go`, `dev_login.go`, `profile.go`, `slug.go`
- Create: `internal/modules/auth/service/service_test.go`
- Create: `internal/modules/auth/public.go`

**Interfaces:**
- Consumes: `gen.Querier`, `db.TxManager`, `contracts.Actor`
- Produces:
  - `service.JWTService` (`Encode(userID int64, role string) (string, error)`, `Verify(token string) (contracts.Actor, error)`)
  - `service.OAuthVerifier` interface + `HTTPOAuthVerifier`
  - `service.Service` (`OAuthLogin`, `DevLogin`, `Profile`)
  - `auth.PublicUserReader` implementing `contracts.UserReader`

- [ ] **Step 1: Write failing unit tests in `internal/modules/auth/service/service_test.go`**
  - `TestJWTService_EncodeVerify_RejectsWrongAlg` (`alg: none` or wrong secret fails).
  - `TestOAuthLogin_NewUser_LinksOAuthAndTouchesSignIn`
  - `TestOAuthLogin_ExistingEmail_LinksNewOAuthWithoutDuplicateUser`
  - `TestOAuthLogin_InvalidProviderOrToken_ReturnsUnauthorized`
  - `TestDevLogin_NonDevEnv_ReturnsForbidden` & `TestDevLogin_EmptyEmail_ReturnsValidation`
  - `TestProfile_NotFoundUser_ReturnsUnauthorized`
- [ ] **Step 2: Run tests to verify they fail**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test ./internal/modules/auth/service/...`
  Expected: FAIL.
- [ ] **Step 3: Implement `errors.go`, `service/*`, and `public.go`**
- [ ] **Step 4: Run tests to verify they pass**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race ./internal/modules/auth/service/...`
  Expected: PASS.

---

### Task 6: `auth` Handler (`routes.go`, `auth_handler.go`, `dto.go`), `module.go`, `internal/app/`, & Binaries (`cmd/api`, `cmd/worker`)

**Files:**
- Create: `internal/modules/auth/handler/dto.go`, `internal/modules/auth/handler/auth_handler.go`, `internal/modules/auth/handler/routes.go`, `internal/modules/auth/handler/auth_handler_test.go`
- Create: `internal/modules/auth/module.go`
- Create: `internal/app/api.go`, `internal/app/worker.go`
- Create: `cmd/api/main.go`, `cmd/worker/main.go`
- Create: `internal/app/api_integration_test.go`

**Interfaces:**
- Consumes: `service.Service`, `middleware.OptionalAuth`, `httpkit`
- Produces:
  - `auth.Module` (`New`, `RegisterRoutes(v1 *gin.RouterGroup, appEnv string)`, `PublicReader() contracts.UserReader`, `TokenVerifier() contracts.TokenVerifier`)
  - `app.NewAPIServer(...)` (mounts `/up`, `/readyz`, `/api/v1/auth/*`), `app.NewWorker(...)`

- [ ] **Step 1: Write failing handler unit tests in `auth_handler_test.go`**
  - `TestPostOAuth_InvalidProvider_Returns422`
  - `TestPostOAuth_Success_Returns200WithTokenAndUserDTO` (asserts exact JSON keys: `id, slug, email, name, avatar_url, about, city, role, available_books_count, created_at`)
  - `TestPostDevLogin_NotMountedInProduction_Returns404`
  - `TestGetProfile_Unauthenticated_Returns401`
- [ ] **Step 2: Run tests to verify they fail**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test ./internal/modules/auth/handler/...`
  Expected: FAIL.
- [ ] **Step 3: Implement `handler/*`, `module.go`, `internal/app/*`, `cmd/api/main.go`, `cmd/worker/main.go`**
- [ ] **Step 4: Run full unit tests, integration tests, and linter**
  Run: `cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./... && go test -race -tags=integration -count=1 ./... && golangci-lint run ./...`
  Expected: All tests PASS and `golangci-lint` (including `depguard`) reports 0 issues.
