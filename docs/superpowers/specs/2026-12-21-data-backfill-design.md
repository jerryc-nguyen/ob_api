# Design Spec: Batch 6 — Data Backfill Tool (`cmd/backfill`)

> **Date:** 2026-12-21
> **Target Repository:** `/Users/nhan/learning/ob_v2/api` (`ob_v2/api`)
> **Legacy Source DB:** `obook_prod_27_06_2022` (100% read-only `SELECT`s)
> **Target DB:** `ob_v2_dev` / `ob_v2_prod`

---

## 1. Scope & Safety

`cmd/backfill` migrates data from the legacy Rails PostgreSQL database to the normalized Go schema idempotently using `OVERRIDING SYSTEM VALUE` and `ON CONFLICT DO NOTHING` / `DO UPDATE`, followed by identity sequence synchronization.

- **Read-only source:** Only `SELECT` queries run against `SOURCE_DATABASE_URL`.
- **Dry-run support:** `--dry-run` counts and logs source records without writing to `TARGET_DATABASE_URL`.
- **Ordered 7-step pipeline:**
  1. `users` & `oauth_accounts` (maps `role` integer `0..15` -> string, deduplicates empty/conflicting emails and slugs).
  2. `books` (deduplicated by `product_key` from `shoppe_products` joined with `product_details` and first `shoppe_attachments.file`).
  3. `user_books` (active `shoppe_products` with `owner_id IS NOT NULL`, mapped to canonical `book_id`).
  4. `collections` & `collection_books` (maps `collection_type` `0..3` -> string, resolves `product_id`/`product_detail_id` -> canonical `book_id`).
  5. `reviews`, `comments`, & `votes` (from `posts` where `type = 'ProductReview' AND deleted_at IS NULL`, `comments` for `Post`/`ProductReview`, `votes` for `Post`/`ProductReview`/`Comment`/`ProductCollection`).
  6. `search_documents` (bulk projection for all migrated `books` and `collections` using `NormalizeSearchText` + `to_tsvector('simple', ...)`).
  7. `sync_sequences` (`setval` on all identity sequences).
