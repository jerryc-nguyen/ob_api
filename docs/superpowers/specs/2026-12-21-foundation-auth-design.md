# Design Spec: Batch 1 — Foundation & `auth` Module

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (Go module: `ob_v2/api`)
> **Reference Source:** `/Users/nhan/learning/ob_v2/api_rails`
> **Architecture Blueprint:** `/Users/nhan/learning/ob_v2/api/docs/architecture/golang-architecture.md`

---

## 1. Scope & Goals

Batch 1 establishes the Go Modular Monolith foundation in `/Users/nhan/learning/ob_v2/api` and delivers the first vertical slice (`auth` module) with 100% API contract parity for the `web/` frontend.

### Included in Batch 1
- Go module bootstrap (`go.mod`), Dual-Binary entrypoints (`cmd/api`, `cmd/worker`), and River/Goose migration CLI (`cmd/migrate`).
- Composition roots (`internal/app/api.go`, `internal/app/worker.go`) using manual constructor injection.
- Typed fail-fast configuration (`internal/config/config.go`).
- Domain-agnostic infrastructure (`internal/platform/*`): `apperr`, `db`, `httpkit`, `logger`, `middleware`, `queue`, `sanitizer`.
- Cross-module contracts (`internal/contracts/auth.go`, `internal/contracts/events.go`).
- PostgreSQL migrations (`00001_enable_extensions.sql`, `00002_create_users_and_oauth_accounts.sql`) running on isolated local databases (`ob_v2_dev`, `ob_v2_test`).
- `auth` module (`internal/modules/auth/*`) implementing:
  - `POST /api/v1/auth/oauth` (Google & Facebook verification, user lookup/creation, JWT issuance)
  - `POST /api/v1/auth/dev_login` (mounted only in `development` / `test`)
  - `GET /api/v1/auth/profile`
  - `contracts.UserReader` (`GetByID`, `GetByIDs`, `GetBySlug`)
- System health endpoints: `GET /up` and `GET /readyz`.
- Tooling & quality gates: `sqlc.yaml`, `.golangci.yml` (with `depguard`), `.mockery.yaml`, `.air.toml`, `Makefile`, `.env.example`.
- Unit tests (`go test -race ./...`) and Postgres integration tests (`//go:build integration`).

### Explicitly Excluded from Batch 1
- `ensure_default_shelves!` cross-module call (omitted from `auth` per design decision).
- `books`, `collections`, `reviews`, `search` modules (Batches 2–5).
- Data migration from legacy `api_rails` Postgres database (Batch 6).

---

## 2. Project Layout & Tooling

```text
api/
├── cmd/
│   ├── api/main.go               # Gin HTTP server + River Insert-Only client
│   ├── worker/main.go            # River Full Worker client
│   └── migrate/main.go           # River schema migrator (invoked by Makefile alongside goose)
├── internal/
│   ├── app/
│   │   ├── api.go                # Manual DI wiring for HTTP API
│   │   └── worker.go             # Manual DI wiring for Background Worker
│   ├── config/
│   │   └── config.go             # caarlos0/env/v11 typed structs (fail-fast)
│   ├── contracts/
│   │   ├── auth.go               # Actor, context helpers, UserSummary, UserReader
│   │   └── events.go             # Shared River queue names (QueueDefault, QueueRating, QueueSearch)
│   ├── platform/
│   │   ├── apperr/               # AppError + Kind enum
│   │   ├── db/                   # pgxpool constructor, TxManager, Postgres error helpers
│   │   ├── httpkit/              # JSON Envelope, Error mapper, ParsePagination
│   │   ├── logger/               # log/slog setup + context field extractor
│   │   ├── middleware/           # RequestID, Recovery, SlogLogger, CORS, OptionalAuth, RequireAuth
│   │   ├── queue/                # River Insert-Only & Worker client factories
│   │   └── sanitizer/            # bluemonday HTML cleaner wrapper
│   └── modules/
│       └── auth/
│           ├── module.go
│           ├── errors.go
│           ├── public.go         # Implements contracts.UserReader
│           ├── handler/
│           │   ├── routes.go
│           │   ├── auth_handler.go
│           │   └── dto.go
│           ├── service/
│           │   ├── service.go
│           │   ├── jwt.go
│           │   ├── oauth_verifier.go
│           │   ├── oauth_login.go
│           │   ├── dev_login.go
│           │   ├── profile.go
│           │   └── slug.go
│           └── store/
│               ├── queries/
│               │   ├── users.sql
│               │   └── oauth_accounts.sql
│               └── gen/          # sqlc generated (emit_interface: true, emit_json_tags: false)
├── migrations/
│   ├── 00001_enable_extensions.sql
│   └── 00002_create_users_and_oauth_accounts.sql
├── docs/                         # swaggo/swag generated OpenAPI docs
├── sqlc.yaml
├── .golangci.yml
├── .mockery.yaml
├── .air.toml
├── .env.example
├── Makefile
├── go.mod
└── go.sum
```

### Configuration (`internal/config/config.go`)
- Uses `caarlos0/env/v11` (+ `godotenv` loaded only if `.env` exists in local dev).
- Required secrets (`DATABASE_URL`, `JWT_SECRET`, `GOOGLE_CLIENT_ID`) use `,required` with **no** `envDefault` fallback.
- `JWTTTL` defaults to `720h` (30 days, matching Rails `30.days.from_now`).
- `AppEnv` defaults to `development`; `AllowedOrigins` defaults to `http://localhost:3000`.
- `FacebookAppID` and `FacebookAppSecret` are optional strings (Facebook verification uses Graph `/me` with user `access_token`, matching Rails).

### Migration Strategy
- `make migrate-up` executes:
  1. `goose -dir migrations postgres "$DATABASE_URL" up`
  2. `go run ./cmd/migrate up` (runs `rivermigrate.New(riverpgxv5.New(pool), nil).Migrate(...)` so River tables `river_job`, `river_leader`, etc. are managed cleanly without requiring a separate `river` CLI installation).

---

## 3. Platform Layer (`internal/platform/`)

| Package | Responsibilities | Key Contracts / Types |
|---|---|---|
| `apperr` | Domain-to-HTTP error abstraction without `net/http` dependency in services. | `Kind` (`BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `Validation`, `Internal`); `AppError{Kind, Message, Err}`; constructors `NotFound`, `Unauthorized`, `Validation`, `Conflict`, `BadRequest`, `Internal`. |
| `db` | `pgxpool` lifecycle, Unit-of-Work transactions, PG error inspection. | `NewPool(ctx, cfg)`, `TxManager` interface (`WithTx(ctx, func(ctx, tx) error)`), `PgxTxManager`, `IsUniqueViolation(err) bool` (`pgconn.PgError.Code == "23505"`). |
| `httpkit` | Standardized JSON envelope and pagination. | `Response[T]{Status bool, Code int, Data T, Message string}`, `OK(c, data, msg)`, `Created(c, data, msg)`, `Error(c, err)`, `ParsePagination(c)` (`page >= 1`, `per_page` default `20`, max `50`). |
| `logger` | `log/slog` JSON (staging/prod) or Text (dev) logger. | `New(appEnv)`, context helpers attaching `request_id` and `user_id` via `slog.InfoContext` / `slog.ErrorContext`. |
| `middleware` | Gin middleware pipeline (`gin.New()`). | Order: `RequestID()` -> `Recovery(log)` -> `SlogLogger(log)` (skip `/up`) -> `CORS(allowedOrigins)`. Auth middlewares: `OptionalAuth(verifier)` and `RequireAuth(verifier)` extracting token from `Authorization: Bearer <token>` or `X-Api-Token`. |
| `queue` | River client factories. | `NewInsertOnlyClient(pool)` (no workers/queues, not started) and `NewWorkerClient(pool, workers, queues)`. |
| `sanitizer` | HTML text cleaning (replaces Rails `HtmlTextCleaner`). | `Sanitizer` wrapping `bluemonday.UGCPolicy()` and `bluemonday.StrictPolicy()`. |

---

## 4. Database Schema (`migrations/`)

### `00001_enable_extensions.sql`
- `-- +goose Up`: `CREATE EXTENSION IF NOT EXISTS pg_trgm; CREATE EXTENSION IF NOT EXISTS unaccent;`
- `-- +goose Down`: `DROP EXTENSION IF EXISTS unaccent; DROP EXTENSION IF EXISTS pg_trgm;`

### `00002_create_users_and_oauth_accounts.sql`
- **`users`:**
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`
  - `email TEXT NOT NULL DEFAULT ''`
  - `name TEXT NOT NULL DEFAULT ''`
  - `slug TEXT NOT NULL UNIQUE`
  - `avatar_url TEXT NOT NULL DEFAULT ''`
  - `about TEXT NOT NULL DEFAULT ''`
  - `city TEXT NOT NULL DEFAULT ''`
  - `role TEXT NOT NULL DEFAULT 'owner'`
  - `available_books_count INTEGER NOT NULL DEFAULT 0`
  - `sign_in_count INTEGER NOT NULL DEFAULT 0`
  - `last_sign_in_at TIMESTAMPTZ`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - Partial unique index: `CREATE UNIQUE INDEX idx_users_lower_email ON users (LOWER(email)) WHERE email <> '';`
- **`oauth_accounts`:**
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`
  - `user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE`
  - `provider TEXT NOT NULL`
  - `uid TEXT NOT NULL`
  - `email TEXT NOT NULL DEFAULT ''`
  - `oauth_name TEXT NOT NULL DEFAULT ''`
  - `oauth_avatar TEXT NOT NULL DEFAULT ''`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - Unique constraint: `CONSTRAINT uq_oauth_accounts_provider_uid UNIQUE (provider, uid)`
  - Index: `CREATE INDEX idx_oauth_accounts_user_id ON oauth_accounts (user_id);`

---

## 5. `auth` Module & Cross-Module Contracts

### `internal/contracts/auth.go`
```go
type Actor struct {
    UserID int64
    Role   string
}

type UserSummary struct {
    ID        int64
    Name      string
    Slug      string
    AvatarURL string
}

type UserReader interface {
    GetByID(ctx context.Context, id int64) (UserSummary, error)
    GetByIDs(ctx context.Context, ids []int64) (map[int64]UserSummary, error)
    GetBySlug(ctx context.Context, slug string) (UserSummary, error)
}
```
- Context helpers: `WithActor(ctx, Actor)` and `ActorFromContext(ctx) (Actor, bool)`.

### Token Verification & Authentication Flow
1. **`middleware.OptionalAuth` / `RequireAuth`:**
   - Reads `Authorization: Bearer <token>`; falls back to `X-Api-Token`.
   - Calls `TokenVerifier.Verify(token)` -> parses HS256 JWT (`github.com/golang-jwt/jwt/v5` with explicit `jwt.WithValidMethods([]string{"HS256"})`), extracts `user_id` and `role`.
   - In `OptionalAuth`: if missing/invalid, continues without actor.
   - In `RequireAuth`: if missing/invalid, aborts with `401` JSON `{ status: false, code: 401, data: nil, message: "Bạn cần đăng nhập để tiếp tục" }`.

### Endpoints (`/api/v1/auth/*`)

1. **`POST /api/v1/auth/oauth`** (Public)
   - Request JSON: `{ "provider": "google_oauth2" | "facebook", "access_token": "...", "id_token": "..." }`
   - Calls `OAuthVerifier.Verify(ctx, provider, accessToken, idToken)`:
     - `google_oauth2`: if `id_token` present -> `GET https://oauth2.googleapis.com/tokeninfo?id_token=...`; else if `access_token` present -> `GET https://www.googleapis.com/oauth2/v3/userinfo` with `Authorization: Bearer <access_token>`. Extracts `sub` (uid), `email`, `name`, `picture`.
     - `facebook`: requires `access_token` -> `GET https://graph.facebook.com/me?fields=id,name,email,picture&access_token=...`. Extracts `id` (uid), `email`, `name`, `picture.data.url`.
     - Uses `http.Client{Timeout: 10 * time.Second}`. If verification fails or `uid` is empty -> `apperr.Unauthorized("Xác thực OAuth không hợp lệ")`.
   - Inside `TxManager.WithTx`:
     - Look up `oauth_accounts` by `(provider, uid)`. If found, load `users` by `user_id`.
     - Else if normalized `email` (`strings.TrimSpace(strings.ToLower(email))`) is non-empty, look up `users` by `LOWER(email)` and link a new `oauth_accounts` row.
     - Else create `users` (with unique slug `<parameterized-name>-<6-hex>`) + `oauth_accounts`.
     - Update `users.sign_in_count = sign_in_count + 1` and `last_sign_in_at = now()`.
   - Sign JWT with `user.ID`, `user.Role`, `exp = now + JWTTTL`.
   - Return `200` `{ status: true, code: 200, data: { token, user }, message: "Đăng nhập thành công" }`.

2. **`POST /api/v1/auth/dev_login`** (Mounted **only** when `AppEnv == "development" || AppEnv == "test"`)
   - Request JSON: `{ "email": "...", "name": "..." }` (`email` required).
   - Normalizes email (`trim` + `lower`). If empty -> `422` (`"Email không được để trống"`).
   - Inside `TxManager.WithTx`: finds user by `LOWER(email)` or creates new `users` record + `oauth_accounts` (`provider: "dev"`, random UUID `uid`).
   - Signs JWT and returns `200` `{ status: true, code: 200, data: { token, user }, message: "Dev login thành công" }`.

3. **`GET /api/v1/auth/profile`** (`OptionalAuth` + explicit check or `RequireAuth`)
   - Uses `ActorFromContext(ctx)`. If absent -> `401` (`"Bạn cần đăng nhập để tiếp tục"`).
   - Queries `users` by `actor.UserID`. If `pgx.ErrNoRows` -> `401` (token references deleted/non-existent user).
   - Returns `200` `{ status: true, code: 200, data: UserDTO, message: "OK" }`.

### `UserDTO` JSON Contract (`handler/dto.go`)
Matches Rails `Auth::Serializers::UserSerializer` field-for-field:
```go
type UserDTO struct {
    ID                  int64     `json:"id"`
    Slug                string    `json:"slug"`
    Email               string    `json:"email"`
    Name                string    `json:"name"`
    AvatarURL           string    `json:"avatar_url"`
    About               string    `json:"about"`
    City                string    `json:"city"`
    Role                string    `json:"role"`
    AvailableBooksCount int32     `json:"available_books_count"`
    CreatedAt           time.Time `json:"created_at"`
}
```

---

## 6. Architecture Guardrails & Testing Strategy

- **`.golangci.yml`:** Enables `depguard` enforcing:
  - No cross-module imports (`auth` cannot import other future modules).
  - `handler/` cannot import `store/` or `pgxpool`.
  - `internal/platform/` cannot import `internal/modules/`.
  - `cmd/api` and `internal/app/api.go` cannot import `worker/` packages.
- **Unit Tests (`go test -race ./...`):**
  - `platform/httpkit` & `platform/middleware`: envelope formatting, pagination bounds, bearer & `X-Api-Token` extraction, `401` responses.
  - `auth/service`: JWT encode/decode & alg validation, OAuth login (new user, existing OAuth, existing email link, invalid provider/token), DevLogin, Profile.
  - `auth/handler`: `httptest` + Gin test mode verifying binding errors (`422`), status codes, and exact JSON keys.
- **Integration Tests (`//go:build integration`):**
  - Runs against `ob_v2_test` with `goose` + `rivermigrate` applied.
  - Verifies `sqlc` queries (`users.sql`, `oauth_accounts.sql`), `LOWER(email)` partial unique index, `(provider, uid)` uniqueness, `UserReader.GetByIDs` batch hydration, and `GET /up` + `GET /readyz`.
