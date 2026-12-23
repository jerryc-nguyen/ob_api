package backfill

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	searchsvc "ob_v2/api/internal/modules/search/service"
)

// BackfillSearchUsers indexes all users into search_documents (entity_type = 'user').
func BackfillSearchUsers(ctx context.Context, dst *pgxpool.Pool, log *slog.Logger, opts Options) error {
	if opts.BatchSize <= 0 {
		opts.BatchSize = 1000
	}

	if opts.DryRun {
		var total int64
		if err := dst.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
			return err
		}
		log.Info("dry-run: users eligible for search_documents", "count", total)
		return nil
	}

	rows, err := dst.Query(ctx, `SELECT id, slug, name, available_books_count FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, availCount int64
			slug, name     string
		)
		if err := rows.Scan(&id, &slug, &name, &availCount); err != nil {
			return err
		}
		st := searchsvc.NormalizeSearchText(name + " " + slug)
		batch.Queue(`
			INSERT INTO search_documents (entity_type, entity_id, slug, title, subtitle, body, search_text, tsv, popularity_score)
			VALUES ('user', $1, $2, $3, $4, '', $5, to_tsvector('simple', $5), $6)
			ON CONFLICT (entity_type, entity_id) DO UPDATE SET
				slug = EXCLUDED.slug, title = EXCLUDED.title, subtitle = EXCLUDED.subtitle,
				search_text = EXCLUDED.search_text, tsv = to_tsvector('simple', EXCLUDED.search_text),
				popularity_score = EXCLUDED.popularity_score, updated_at = now()`,
			id, slug, name, slug, st, int32(availCount))
		count++
		if batch.Len() >= opts.BatchSize {
			if err := execBatch(ctx, dst, batch); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := execBatch(ctx, dst, batch); err != nil {
		return err
	}

	log.Info("backfilled user search_documents", "count", count)
	return nil
}

func execBatch(ctx context.Context, dst *pgxpool.Pool, b *pgx.Batch) error {
	if b.Len() == 0 {
		return nil
	}
	br := dst.SendBatch(ctx, b)
	defer br.Close()
	for i := 0; i < b.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}
