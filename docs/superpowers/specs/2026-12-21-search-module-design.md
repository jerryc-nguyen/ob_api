# Design Spec: Batch 5 — `search` Module & Search Sync Worker

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (`ob_v2/api`)
> **Reference Source:** `/Users/nhan/learning/ob_v2/api_rails/app/modules/search`

---

## 1. Scope & Goals

Batch 5 implements the `search` bounded context (`GET /api/v1/search/books`, `GET /api/v1/search/autocomplete`) backed by a dedicated `search_documents` read projection on PostgreSQL (`tsvector` + `pg_trgm` + Vietnamese accent-insensitive normalization) and asynchronous River sync workers (`SearchDocUpsertArgs`, `SearchDocDeleteArgs`).

## 2. Database Schema (`migrations/00006_create_search_documents.sql`)

- **`search_documents`**:
  - `id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY`
  - `entity_type TEXT NOT NULL CHECK (entity_type IN ('book', 'collection'))`
  - `entity_id BIGINT NOT NULL`
  - `slug TEXT NOT NULL`
  - `title TEXT NOT NULL`
  - `subtitle TEXT NOT NULL DEFAULT ''`
  - `body TEXT NOT NULL DEFAULT ''`
  - `search_text TEXT NOT NULL DEFAULT ''`
  - `tsv TSVECTOR`
  - `popularity_score INTEGER NOT NULL DEFAULT 0`
  - `metadata JSONB NOT NULL DEFAULT '{}'::jsonb`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `CONSTRAINT uq_search_documents_entity UNIQUE (entity_type, entity_id)`
  - Indexes: `idx_search_documents_tsv` (`GIN (tsv)`), `idx_search_documents_trgm` (`GIN (search_text gin_trgm_ops)`), `idx_search_documents_type_pop` (`(entity_type, popularity_score DESC, created_at DESC)`).

## 3. River Sync Events & Publishers

- **`internal/contracts/events.go`**:
  - `SearchDocUpsertArgs`: `EntityType`, `EntityID`, `Slug`, `Title`, `Subtitle`, `Body`, `PopularityScore`, `Metadata json.RawMessage` (`Kind: "search.doc_upsert"`).
  - `SearchDocDeleteArgs`: `EntityType`, `EntityID` (`Kind: "search.doc_delete"`).
- **Worker (`internal/modules/search/worker/sync_document_worker.go`)**:
  - Consumes `SearchDocUpsertArgs` & `SearchDocDeleteArgs` in `cmd/worker` (`QueueSearchIndex`).
  - Normalizes `title + " " + subtitle + " " + body` via `NormalizeSearchText` and runs idempotent `UpsertSearchDocument`.
- **Publishers**:
  - `books/service`: `AddMyBook` (when creating a new catalog book) enqueues `SearchDocUpsertArgs` via `river.InsertTx` in `TxManager.WithTx`.
  - `collections/service`: `CreateCollection` (when `!is_default`) and `ToggleBook` (updating `books_count`) enqueue `SearchDocUpsertArgs` via `river.InsertTx` in `TxManager.WithTx`.

## 4. Endpoints

- `GET /api/v1/search/books`: `q`, `page`, `per_page <= 50`. Blank normalized `q` returns `items: []`, `meta: {1, 0, 0}`. Matches `search_text ILIKE '%' || $1 || '%'` or `tsv @@ plainto_tsquery('simple', $1)`, ordered by `popularity_score DESC, created_at DESC`, batch-hydrates books via `contracts.BookReader.GetByIDs`.
- `GET /api/v1/search/autocomplete`: `q`. Blank normalized `q` returns `{ books: [], collections: [] }`. Returns up to 5 books (hydrated via `BookReader.GetByIDs`) and up to 3 collections.
