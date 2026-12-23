package backfill

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	searchsvc "ob_v2/api/internal/modules/search/service"
)

type Options struct {
	DryRun    bool
	BatchSize int
}

type Runner struct {
	src  *pgxpool.Pool
	dst  *pgxpool.Pool
	log  *slog.Logger
	opts Options
}

func NewRunner(src, dst *pgxpool.Pool, log *slog.Logger, opts Options) *Runner {
	if opts.BatchSize <= 0 {
		opts.BatchSize = 1000
	}
	return &Runner{src: src, dst: dst, log: log, opts: opts}
}

func (r *Runner) Run(ctx context.Context) error {
	userIDs, err := r.migrateUsers(ctx)
	if err != nil {
		return fmt.Errorf("migrate users: %w", err)
	}
	if err := r.migrateOAuthAccounts(ctx); err != nil {
		return fmt.Errorf("migrate oauth_accounts: %w", err)
	}

	pkToBookID, prodIDToBookID, pdIDToBookID, err := r.migrateBooks(ctx)
	if err != nil {
		return fmt.Errorf("migrate books: %w", err)
	}
	if err := r.migrateUserBooks(ctx, pkToBookID); err != nil {
		return fmt.Errorf("migrate user_books: %w", err)
	}
	if err := r.migrateCollections(ctx); err != nil {
		return fmt.Errorf("migrate collections: %w", err)
	}
	if err := r.migrateCollectionBooks(ctx, prodIDToBookID, pdIDToBookID); err != nil {
		return fmt.Errorf("migrate collection_books: %w", err)
	}
	reviewIDs, err := r.migrateReviews(ctx, pkToBookID, prodIDToBookID)
	if err != nil {
		return fmt.Errorf("migrate reviews: %w", err)
	}
	if err := r.migrateComments(ctx, reviewIDs); err != nil {
		return fmt.Errorf("migrate comments: %w", err)
	}
	if err := r.migrateVotes(ctx); err != nil {
		return fmt.Errorf("migrate votes: %w", err)
	}
	if err := r.migrateChatHistory(ctx); err != nil {
		return fmt.Errorf("migrate chat history: %w", err)
	}
	if err := r.migratePhotos(ctx, prodIDToBookID, reviewIDs, userIDs); err != nil {
		return fmt.Errorf("migrate photos: %w", err)
	}
	if err := r.syncPrimaryPhotos(ctx); err != nil {
		return fmt.Errorf("sync primary photos: %w", err)
	}
	if err := r.backfillSearchDocuments(ctx); err != nil {
		return fmt.Errorf("backfill search_documents: %w", err)
	}
	if err := r.syncSequences(ctx); err != nil {
		return fmt.Errorf("sync sequences: %w", err)
	}
	return nil
}

func (r *Runner) flushBatch(ctx context.Context, b *pgx.Batch) error {
	if r.opts.DryRun || b.Len() == 0 {
		return nil
	}
	br := r.dst.SendBatch(ctx, b)
	defer br.Close()
	for i := 0; i < b.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) migrateUsers(ctx context.Context) (map[int64]struct{}, error) {
	userIDs := make(map[int64]struct{})
	rows, err := r.src.Query(ctx, `
		SELECT id, COALESCE(email,''), COALESCE(name,''), COALESCE(oauth_name,''), COALESCE(slug,''),
		       COALESCE(oauth_avatar,''), COALESCE(about,''), COALESCE(city,''), COALESCE(role,0),
		       COALESCE(available_books_count,0), COALESCE(sign_in_count,0), last_sign_in_at, created_at, updated_at
		FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	seenSlugs := make(map[string]struct{})
	seenEmails := make(map[string]struct{})
	batch := &pgx.Batch{}
	var count int

	for rows.Next() {
		var (
			id, availCount, signInCount, roleCode int64
			email, name, oauthName, slug          string
			avatar, about, city                   string
			lastSignIn                            pgtype.Timestamptz
			createdAt, updatedAt                  time.Time
		)
		if err := rows.Scan(&id, &email, &name, &oauthName, &slug, &avatar, &about, &city, &roleCode, &availCount, &signInCount, &lastSignIn, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		if name == "" {
			name = oauthName
		}
		email = NormalizeEmail(email)
		if email != "" {
			if _, dup := seenEmails[email]; dup {
				email = ""
			} else {
				seenEmails[email] = struct{}{}
			}
		}
		slug = strings.TrimSpace(slug)
		if slug == "" {
			slug = fmt.Sprintf("user-%d", id)
		}
		if _, dup := seenSlugs[slug]; dup {
			slug = fmt.Sprintf("%s-%d", slug, id)
		}
		seenSlugs[slug] = struct{}{}
		userIDs[id] = struct{}{}

		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO users (id, email, name, slug, avatar_url, about, city, role, available_books_count, sign_in_count, last_sign_in_at, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT DO NOTHING`,
				id, email, name, slug, avatar, about, city, MapUserRole(int(roleCode)), int32(availCount), int32(signInCount), lastSignIn, createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return nil, err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return nil, err
	}
	r.log.Info("migrated users", "count", count, "dry_run", r.opts.DryRun)
	return userIDs, nil
}

func (r *Runner) migrateOAuthAccounts(ctx context.Context) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, user_id, COALESCE(provider,''), COALESCE(uid,''), COALESCE(email,''), COALESCE(oauth_name,''), COALESCE(oauth_avatar,''), created_at, updated_at
		FROM oauths WHERE user_id IS NOT NULL AND provider <> '' AND uid <> '' ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, userID                     int64
			provider, uid, email, nm, av   string
			createdAt, updatedAt           time.Time
		)
		if err := rows.Scan(&id, &userID, &provider, &uid, &email, &nm, &av, &createdAt, &updatedAt); err != nil {
			return err
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO oauth_accounts (id, user_id, provider, uid, email, oauth_name, oauth_avatar, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
				ON CONFLICT DO NOTHING`,
				id, userID, provider, uid, NormalizeEmail(email), nm, av, createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated oauth_accounts", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) migrateBooks(ctx context.Context) (map[string]int64, map[int64]int64, map[int64]int64, error) {
	pkToBookID := make(map[string]int64)
	prodIDToBookID := make(map[int64]int64)
	pdIDToBookID := make(map[int64]int64)

	rows, err := r.src.Query(ctx, `
		SELECT DISTINCT ON (sp.product_key)
			sp.id,
			COALESCE(sp.slug, ''),
			sp.product_key,
			COALESCE(sp.name, 'Untitled'),
			COALESCE(sp.author, ''),
			sp.isbn13,
			COALESCE(sp.description, ''),
			'',
			COALESCE(pd.obook_rating_average, sp.rating_average, 0),
			COALESCE(pd.obook_rating_count, sp.rating_count, 0),
			COALESCE(pd.owners_count, 1),
			sp.created_at,
			sp.updated_at
		FROM shoppe_products sp
		LEFT JOIN product_details pd ON pd.product_key = sp.product_key
		WHERE sp.deleted_at IS NULL AND sp.product_key IS NOT NULL AND sp.product_key <> ''
		ORDER BY sp.product_key, sp.id DESC`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()

	seenSlugs := make(map[string]struct{})
	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, ratingCount, ownersCount int64
			slug, pk, name, author, desc string
			coverURL                     string
			isbn13                       *int64
			ratingAvg                    float64
			createdAt, updatedAt         time.Time
		)
		if err := rows.Scan(&id, &slug, &pk, &name, &author, &isbn13, &desc, &coverURL, &ratingAvg, &ratingCount, &ownersCount, &createdAt, &updatedAt); err != nil {
			return nil, nil, nil, err
		}
		slug = strings.TrimSpace(slug)
		if slug == "" {
			slug = pk
		}
		if _, dup := seenSlugs[slug]; dup {
			slug = fmt.Sprintf("%s-%d", slug, id)
		}
		seenSlugs[slug] = struct{}{}
		pkToBookID[pk] = id
		count++

		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO books (id, slug, product_key, name, author, isbn13, description, cover_image_url, rating_average, rating_count, owners_count, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT DO NOTHING`,
				id, slug, pk, name, author, isbn13, desc, coverURL, ratingAvg, int32(ratingCount), int32(ownersCount), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return nil, nil, nil, err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return nil, nil, nil, err
	}

	// Build legacy shoppe_products.id & product_detail_id -> canonical book_id lookup
	mapRows, err := r.src.Query(ctx, `SELECT id, product_key, product_detail_id FROM shoppe_products WHERE product_key IS NOT NULL AND product_key <> ''`)
	if err != nil {
		return nil, nil, nil, err
	}
	defer mapRows.Close()
	for mapRows.Next() {
		var spID int64
		var pk string
		var pdID *int64
		if err := mapRows.Scan(&spID, &pk, &pdID); err != nil {
			return nil, nil, nil, err
		}
		if bookID, ok := pkToBookID[pk]; ok {
			prodIDToBookID[spID] = bookID
			if pdID != nil {
				pdIDToBookID[*pdID] = bookID
			}
		}
	}
	if err := mapRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	r.log.Info("migrated books", "count", count, "dry_run", r.opts.DryRun)
	return pkToBookID, prodIDToBookID, pdIDToBookID, nil
}

func (r *Runner) migrateUserBooks(ctx context.Context, pkToBookID map[string]int64) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, owner_id, product_key, created_at, updated_at
		FROM shoppe_products
		WHERE deleted_at IS NULL AND owner_id IS NOT NULL AND product_key IS NOT NULL AND product_key <> ''
		ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, ownerID          int64
			pk                   string
			createdAt, updatedAt time.Time
		)
		if err := rows.Scan(&id, &ownerID, &pk, &createdAt, &updatedAt); err != nil {
			return err
		}
		bookID, ok := pkToBookID[pk]
		if !ok {
			continue
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO user_books (id, user_id, book_id, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5)
				ON CONFLICT DO NOTHING`,
				id, ownerID, bookID, createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated user_books", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) migrateCollections(ctx context.Context) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, COALESCE(owner_id, 0), COALESCE(name, 'Collection'), COALESCE(slug, ''), COALESCE(description, ''),
		       COALESCE(banner_url, ''), COALESCE(collection_type, 0), COALESCE(is_default, false), COALESCE(books_count, 0),
		       created_at, updated_at
		FROM collections ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	seenSlugs := make(map[string]struct{})
	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, ownerID, colType, booksCount int64
			name, slug, desc, banner         string
			isDefault                        bool
			createdAt, updatedAt             time.Time
		)
		if err := rows.Scan(&id, &ownerID, &name, &slug, &desc, &banner, &colType, &isDefault, &booksCount, &createdAt, &updatedAt); err != nil {
			return err
		}
		slug = strings.TrimSpace(slug)
		if slug == "" {
			slug = fmt.Sprintf("col-%d", id)
		}
		if _, dup := seenSlugs[slug]; dup {
			slug = fmt.Sprintf("%s-%d", slug, id)
		}
		seenSlugs[slug] = struct{}{}
		count++

		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO collections (id, owner_id, name, slug, description, banner_url, collection_type, is_default, books_count, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
				ON CONFLICT DO NOTHING`,
				id, ownerID, name, slug, desc, banner, MapCollectionType(int(colType)), isDefault, int32(booksCount), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated collections", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) migrateCollectionBooks(ctx context.Context, prodIDToBookID, pdIDToBookID map[int64]int64) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, collection_id, product_id, product_detail_id, COALESCE(votes_count, 0), created_at, updated_at
		FROM product_collections WHERE collection_id IS NOT NULL ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, colID, votesCount int64
			prodID, pdID          *int64
			createdAt, updatedAt  time.Time
		)
		if err := rows.Scan(&id, &colID, &prodID, &pdID, &votesCount, &createdAt, &updatedAt); err != nil {
			return err
		}
		var bookID int64
		if prodID != nil {
			bookID = prodIDToBookID[*prodID]
		}
		if bookID == 0 && pdID != nil {
			bookID = pdIDToBookID[*pdID]
		}
		if bookID == 0 {
			continue
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO collection_books (id, collection_id, book_id, votes_count, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6)
				ON CONFLICT DO NOTHING`,
				id, colID, bookID, int32(votesCount), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated collection_books", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) migrateReviews(ctx context.Context, pkToBookID map[string]int64, prodIDToBookID map[int64]int64) (map[int64]struct{}, error) {
	reviewIDs := make(map[int64]struct{})
	rows, err := r.src.Query(ctx, `
		SELECT id, COALESCE(user_id, 0), product_id, COALESCE(product_key, ''), COALESCE(title, ''),
		       COALESCE(content, ''), COALESCE(content_html, ''), COALESCE(vote_star, 0),
		       COALESCE(confirmed_origin, true), COALESCE(cached_votes_up, 0), COALESCE(comments_count, 0),
		       created_at, updated_at
		FROM posts WHERE type = 'ProductReview' AND deleted_at IS NULL ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, userID, voteStar, votesUp, comCount int64
			prodID                                  *int64
			pk, title, content, contentHTML         string
			confirmedOrigin                         bool
			createdAt, updatedAt                    time.Time
		)
		if err := rows.Scan(&id, &userID, &prodID, &pk, &title, &content, &contentHTML, &voteStar, &confirmedOrigin, &votesUp, &comCount, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		var bookID int64
		if pk != "" {
			bookID = pkToBookID[pk]
		}
		if bookID == 0 && prodID != nil {
			bookID = prodIDToBookID[*prodID]
		}
		if bookID == 0 {
			continue
		}
		reviewIDs[id] = struct{}{}
		count++

		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO reviews (id, user_id, book_id, product_key, title, content, content_html, vote_star, confirmed_origin, cached_votes_up, comments_count, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT DO NOTHING`,
				id, userID, bookID, pk, title, content, contentHTML, ClampVoteStar(int32(voteStar)), confirmedOrigin, int32(votesUp), int32(comCount), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return nil, err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return nil, err
	}
	r.log.Info("migrated reviews", "count", count, "dry_run", r.opts.DryRun)
	return reviewIDs, nil
}

func (r *Runner) migrateComments(ctx context.Context, reviewIDs map[int64]struct{}) error {
	rows, err := r.src.Query(ctx, `
		SELECT c.id,
		       CASE
		           WHEN c.commentable_type = 'Activity' THEN a.trackable_id
		           ELSE c.commentable_id
		       END AS review_id,
		       COALESCE(c.user_id, 0),
		       c.parent_id,
		       COALESCE(c.comment, ''),
		       COALESCE(c.cached_votes_up, 0),
		       c.created_at,
		       c.updated_at
		FROM comments c
		LEFT JOIN activities a
		       ON c.commentable_type = 'Activity' AND a.id = c.commentable_id
		WHERE (
		          c.commentable_type IN ('Post', 'ProductReview')
		          AND c.commentable_id IS NOT NULL
		      )
		   OR (
		          c.commentable_type = 'Activity'
		          AND a.trackable_type = 'Post'
		          AND a.trackable_id IS NOT NULL
		      )
		ORDER BY c.id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, reviewID, userID, votesUp int64
			parentID                      *int64
			body                          string
			createdAt, updatedAt          time.Time
		)
		if err := rows.Scan(&id, &reviewID, &userID, &parentID, &body, &votesUp, &createdAt, &updatedAt); err != nil {
			return err
		}
		if _, ok := reviewIDs[reviewID]; !ok {
			continue
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO comments (id, commentable_type, commentable_id, user_id, parent_id, comment, cached_votes_up, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,'Post',$2,$3,$4,$5,$6,$7,$8)
				ON CONFLICT DO NOTHING`,
				id, reviewID, userID, parentID, body, int32(votesUp), createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	if !r.opts.DryRun {
		if _, err := r.dst.Exec(ctx, `
			UPDATE reviews r
			SET comments_count = COALESCE(c.cnt, 0)
			FROM (
				SELECT commentable_id, COUNT(*)::integer AS cnt
				FROM comments
				WHERE commentable_type = 'Post'
				GROUP BY commentable_id
			) c
			WHERE r.id = c.commentable_id`); err != nil {
			return err
		}
	}
	r.log.Info("migrated comments", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) migrateVotes(ctx context.Context) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, voter_id, COALESCE(votable_type, ''), votable_id, created_at
		FROM votes WHERE voter_id IS NOT NULL AND votable_id IS NOT NULL ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, voterID, votableID int64
			votableType            string
			createdAt              time.Time
		)
		if err := rows.Scan(&id, &voterID, &votableType, &votableID, &createdAt); err != nil {
			return err
		}
		targetType, ok := MapVotableType(votableType)
		if !ok {
			continue
		}
		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO votes (id, user_id, target_type, target_id, created_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5)
				ON CONFLICT DO NOTHING`,
				id, voterID, targetType, votableID, createdAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated votes", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) backfillSearchDocuments(ctx context.Context) error {
	if r.opts.DryRun {
		r.log.Info("skipping search_documents in dry_run")
		return nil
	}

	bRows, err := r.dst.Query(ctx, `SELECT id, slug, name, author, description, rating_count FROM books`)
	if err != nil {
		return err
	}
	defer bRows.Close()

	batch := &pgx.Batch{}
	var count int
	for bRows.Next() {
		var (
			id, ratingCount int64
			slug, name, author, desc string
		)
		if err := bRows.Scan(&id, &slug, &name, &author, &desc, &ratingCount); err != nil {
			return err
		}
		st := searchsvc.NormalizeSearchText(name + " " + author + " " + desc)
		batch.Queue(`
			INSERT INTO search_documents (entity_type, entity_id, slug, title, subtitle, body, search_text, tsv, popularity_score)
			VALUES ('book', $1, $2, $3, $4, $5, $6, to_tsvector('simple', $6), $7)
			ON CONFLICT (entity_type, entity_id) DO UPDATE SET
				slug = EXCLUDED.slug, title = EXCLUDED.title, subtitle = EXCLUDED.subtitle,
				body = EXCLUDED.body, search_text = EXCLUDED.search_text,
				tsv = to_tsvector('simple', EXCLUDED.search_text),
				popularity_score = EXCLUDED.popularity_score, updated_at = now()`,
			id, slug, name, author, desc, st, int32(ratingCount))
		count++
		if batch.Len() >= r.opts.BatchSize {
			if err := r.flushBatch(ctx, batch); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	if err := bRows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}

	cRows, err := r.dst.Query(ctx, `SELECT id, slug, name, description, books_count FROM collections WHERE is_default = false`)
	if err != nil {
		return err
	}
	defer cRows.Close()
	batch = &pgx.Batch{}
	for cRows.Next() {
		var (
			id, booksCount   int64
			slug, name, desc string
		)
		if err := cRows.Scan(&id, &slug, &name, &desc, &booksCount); err != nil {
			return err
		}
		st := searchsvc.NormalizeSearchText(name + " " + desc)
		batch.Queue(`
			INSERT INTO search_documents (entity_type, entity_id, slug, title, subtitle, body, search_text, tsv, popularity_score)
			VALUES ('collection', $1, $2, $3, '', $4, $5, to_tsvector('simple', $5), $6)
			ON CONFLICT (entity_type, entity_id) DO UPDATE SET
				slug = EXCLUDED.slug, title = EXCLUDED.title, body = EXCLUDED.body,
				search_text = EXCLUDED.search_text, tsv = to_tsvector('simple', EXCLUDED.search_text),
				popularity_score = EXCLUDED.popularity_score, updated_at = now()`,
			id, slug, name, desc, st, int32(booksCount))
		count++
		if batch.Len() >= r.opts.BatchSize {
			if err := r.flushBatch(ctx, batch); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	if err := cRows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}

	uRows, err := r.dst.Query(ctx, `SELECT id, slug, name, available_books_count FROM users`)
	if err != nil {
		return err
	}
	defer uRows.Close()
	batch = &pgx.Batch{}
	for uRows.Next() {
		var (
			id, availCount int64
			slug, name     string
		)
		if err := uRows.Scan(&id, &slug, &name, &availCount); err != nil {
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
		if batch.Len() >= r.opts.BatchSize {
			if err := r.flushBatch(ctx, batch); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	if err := uRows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("backfilled search_documents", "count", count)
	return nil
}

func (r *Runner) migratePhotos(ctx context.Context, prodIDToBookID map[int64]int64, reviewIDs, userIDs map[int64]struct{}) error {
	rows, err := r.src.Query(ctx, `
		SELECT id, COALESCE(attachable_type, ''), COALESCE(attachable_id, 0),
		       COALESCE(type, ''), COALESCE(file, ''), COALESCE(file_name, ''),
		       COALESCE(file_type, ''), COALESCE(file_size, 0),
		       COALESCE(width, 0), COALESCE(height, 0), COALESCE(nth, 0),
		       uploader_id, created_at, updated_at
		FROM shoppe_attachments
		WHERE attachable_type IN ('Shoppe::Product', 'Post', 'User')
		  AND attachable_id IS NOT NULL
		  AND file IS NOT NULL AND file <> ''
		ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	batch := &pgx.Batch{}
	var count int
	for rows.Next() {
		var (
			id, rawAttachableID                        int64
			fileSize, width, height, nth               int64
			attachableType, stiType, file, fileName    string
			fileType                                   string
			uploaderID                                 *int64
			createdAt, updatedAt                       time.Time
		)
		if err := rows.Scan(
			&id, &attachableType, &rawAttachableID,
			&stiType, &file, &fileName,
			&fileType, &fileSize,
			&width, &height, &nth,
			&uploaderID, &createdAt, &updatedAt,
		); err != nil {
			return err
		}

		targetType, role, ok := MapAttachmentTarget(attachableType, stiType)
		if !ok {
			continue
		}
		filePath, thumbPath := BuildAttachmentPaths(id, file)
		if filePath == "" {
			continue
		}

		var targetID int64
		switch targetType {
		case "book":
			targetID = prodIDToBookID[rawAttachableID]
		case "review":
			if _, exists := reviewIDs[rawAttachableID]; exists {
				targetID = rawAttachableID
			}
		case "user":
			if _, exists := userIDs[rawAttachableID]; exists {
				targetID = rawAttachableID
			}
		}
		if targetID == 0 {
			continue
		}

		count++
		if !r.opts.DryRun {
			batch.Queue(`
				INSERT INTO photos (id, attachable_type, attachable_id, role, file_path, thumb_path, file_name, file_type, file_size, width, height, nth, uploader_id, created_at, updated_at)
				OVERRIDING SYSTEM VALUE
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
				ON CONFLICT (id) DO NOTHING`,
				id, targetType, targetID, role, filePath, thumbPath, fileName, fileType, int32(fileSize), int32(width), int32(height), int32(nth), uploaderID, createdAt, updatedAt)
			if batch.Len() >= r.opts.BatchSize {
				if err := r.flushBatch(ctx, batch); err != nil {
					return err
				}
				batch = &pgx.Batch{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := r.flushBatch(ctx, batch); err != nil {
		return err
	}
	r.log.Info("migrated photos", "count", count, "dry_run", r.opts.DryRun)
	return nil
}

func (r *Runner) syncPrimaryPhotos(ctx context.Context) error {
	if r.opts.DryRun {
		return nil
	}
	if _, err := r.dst.Exec(ctx, `
		UPDATE books b
		SET cover_image_url = p.file_path
		FROM (
			SELECT DISTINCT ON (attachable_id) attachable_id, file_path
			FROM photos
			WHERE attachable_type = 'book'
			ORDER BY attachable_id, nth ASC, id ASC
		) p
		WHERE b.id = p.attachable_id AND b.cover_image_url <> p.file_path`); err != nil {
		return fmt.Errorf("sync book cover_image_url: %w", err)
	}
	if _, err := r.dst.Exec(ctx, `
		UPDATE users u
		SET avatar_url = p.file_path
		FROM (
			SELECT DISTINCT ON (attachable_id) attachable_id, file_path
			FROM photos
			WHERE attachable_type = 'user' AND role = 'avatar'
			ORDER BY attachable_id, id DESC
		) p
		WHERE u.id = p.attachable_id AND u.avatar_url <> p.file_path`); err != nil {
		return fmt.Errorf("sync user avatar_url: %w", err)
	}
	r.log.Info("synced primary photos to books and users")
	return nil
}

func (r *Runner) syncSequences(ctx context.Context) error {
	if r.opts.DryRun {
		return nil
	}
	tables := []string{
		"users", "oauth_accounts", "books", "photos", "user_books",
		"collections", "collection_books", "reviews", "comments", "votes", "search_documents",
		"conversations", "conversation_members", "messages",
	}
	for _, tbl := range tables {
		q := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE((SELECT MAX(id) FROM %s), 1), true)", tbl, tbl)
		if _, err := r.dst.Exec(ctx, q); err != nil {
			return fmt.Errorf("sync sequence %s: %w", tbl, err)
		}
	}
	r.log.Info("synced identity sequences", "tables", len(tables))
	return nil
}
