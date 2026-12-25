package library

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type AddMyBookInput struct {
	ProductKey            string
	SourceKey             string
	Name                  string
	Author                string
	Description           string
	Isbn13                *int64
	CoverImageURL         string
	ImageURLs             []string
	Publisher             string
	Company               string
	Translator            string
	PageCount             *int32
	Size                  string
	CoverType             string
	PublishedAt           *time.Time
	UserUploadedImageURLs []string
}

func (s *Service) AddMyBook(ctx context.Context, input AddMyBookInput) (presenter.BookItem, bool, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return presenter.BookItem{}, false, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	// 1. Check SourceKey first
	if sourceKey := strings.TrimSpace(input.SourceKey); sourceKey != "" {
		book, err := s.queries.GetBookBySourceKey(ctx, sourceKey)
		if err == nil {
			return s.linkExistingCatalogBook(ctx, actor.UserID, book, input)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return presenter.BookItem{}, false, apperr.Internal("Không thể tìm sách", err)
		}
	}

	// 2. Check explicit ProductKey or deterministic ProductKey
	if explicitKey := strings.TrimSpace(input.ProductKey); explicitKey != "" {
		book, err := s.queries.GetBookByProductKey(ctx, explicitKey)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return presenter.BookItem{}, false, apperr.NotFound("Không tìm thấy sách trong catalog", err)
			}
			return presenter.BookItem{}, false, apperr.Internal("Không thể tìm sách", err)
		}
		return s.linkExistingCatalogBook(ctx, actor.UserID, book, input)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return presenter.BookItem{}, false, apperr.Validation("Tên sách không được để trống", nil)
	}

	productKey := GenerateProductKey(name, input.Author)
	book, err := s.queries.GetBookByProductKey(ctx, productKey)
	if err == nil {
		return s.linkExistingCatalogBook(ctx, actor.UserID, book, input)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return presenter.BookItem{}, false, apperr.Internal("Không thể tìm sách", err)
	}

	return s.createNewBook(ctx, actor.UserID, productKey, input)
}

func (s *Service) linkExistingCatalogBook(ctx context.Context, userID int64, book gen.Book, input AddMyBookInput) (presenter.BookItem, bool, error) {
	existing, err := s.queries.GetActiveUserBookByUserAndBook(ctx, gen.GetActiveUserBookByUserAndBookParams{
		UserID: userID,
		BookID: book.ID,
	})
	if err == nil {
		var publishedAt *time.Time
		if existing.PublishedAt.Valid {
			t := existing.PublishedAt.Time
			publishedAt = &t
		}
		return presenter.BookItem{
			ID:                    existing.UserBookID,
			BookID:                existing.BookID,
			Slug:                  existing.Slug,
			ProductKey:            existing.ProductKey,
			SourceKey:             existing.SourceKey,
			Name:                  presenter.CoalesceStr(existing.CustomName, existing.Name),
			Author:                presenter.CoalesceStr(existing.CustomAuthor, existing.Author),
			Isbn13:                existing.Isbn13,
			Description:           presenter.CoalesceStr(existing.CustomDescription, existing.Description),
			CoverImageURL:         existing.CoverImageUrl,
			ImageURLs:             existing.ImageUrls,
			Publisher:             existing.Publisher,
			Company:               existing.Company,
			Translator:            existing.Translator,
			PageCount:             existing.PageCount,
			Size:                  existing.Size,
			CoverType:             existing.CoverType,
			PublishedAt:           publishedAt,
			UserUploadedImageURLs: existing.UserUploadedImageUrls,
			RatingAverage:         existing.RatingAverage,
			RatingCount:           existing.RatingCount,
			OwnerID:               existing.UserID,
			OwnersCount:           existing.OwnersCount,
			CreatedAt:             existing.UserBookCreatedAt.Time,
		}, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return presenter.BookItem{}, false, apperr.Internal("Không thể kiểm tra thư viện", err)
	}

	var out presenter.BookItem
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		sourceKey := strings.TrimSpace(input.SourceKey)
		if sourceKey != "" && book.SourceKey == "" {
			if err := qtx.UpdateBookSourceKeyIfEmpty(ctx, gen.UpdateBookSourceKeyIfEmptyParams{
				ID:        book.ID,
				SourceKey: sourceKey,
			}); err != nil {
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
					return err
				}
			}
		}

		var cName, cAuthor, cDesc *string
		if v := strings.TrimSpace(input.Name); v != "" && v != book.Name {
			cName = &v
		}
		if v := strings.TrimSpace(input.Author); v != "" && v != book.Author {
			cAuthor = &v
		}
		if v := strings.TrimSpace(input.Description); v != "" && v != book.Description {
			cDesc = &v
		}

		userImgs := cleanURLSlice(input.UserUploadedImageURLs)
		ub, err := qtx.CreateUserBook(ctx, gen.CreateUserBookParams{
			UserID:                userID,
			BookID:                book.ID,
			CustomName:            cName,
			CustomAuthor:          cAuthor,
			CustomDescription:     cDesc,
			UserUploadedImageUrls: userImgs,
		})
		if err != nil {
			return err
		}

		updatedBook, err := qtx.IncrementBookOwnersCount(ctx, gen.IncrementBookOwnersCountParams{
			ID:          book.ID,
			OwnersCount: 1,
		})
		if err != nil {
			return err
		}

		var publishedAt *time.Time
		if updatedBook.PublishedAt.Valid {
			t := updatedBook.PublishedAt.Time
			publishedAt = &t
		}
		out = presenter.BookItem{
			ID:                    ub.ID,
			BookID:                updatedBook.ID,
			Slug:                  updatedBook.Slug,
			ProductKey:            updatedBook.ProductKey,
			SourceKey:             updatedBook.SourceKey,
			Name:                  presenter.CoalesceStr(ub.CustomName, updatedBook.Name),
			Author:                presenter.CoalesceStr(ub.CustomAuthor, updatedBook.Author),
			Isbn13:                updatedBook.Isbn13,
			Description:           presenter.CoalesceStr(ub.CustomDescription, updatedBook.Description),
			CoverImageURL:         updatedBook.CoverImageUrl,
			ImageURLs:             updatedBook.ImageUrls,
			Publisher:             updatedBook.Publisher,
			Company:               updatedBook.Company,
			Translator:            updatedBook.Translator,
			PageCount:             updatedBook.PageCount,
			Size:                  updatedBook.Size,
			CoverType:             updatedBook.CoverType,
			PublishedAt:           publishedAt,
			UserUploadedImageURLs: ub.UserUploadedImageUrls,
			RatingAverage:         updatedBook.RatingAverage,
			RatingCount:           updatedBook.RatingCount,
			OwnerID:               userID,
			OwnersCount:           updatedBook.OwnersCount,
			CreatedAt:             ub.CreatedAt.Time,
		}
		return nil
	})
	if err != nil {
		return presenter.BookItem{}, false, apperr.Internal("Không thể thêm sách vào thư viện", err)
	}
	return out, true, nil
}

func (s *Service) createNewBook(ctx context.Context, userID int64, productKey string, input AddMyBookInput) (presenter.BookItem, bool, error) {
	name := strings.TrimSpace(input.Name)
	slug := productKey
	if _, err := s.queries.GetBookBySlug(ctx, slug); err == nil {
		slug = productKey + "-" + randomSuffix4Hex()
	}

	imageURLs := cleanURLSlice(input.ImageURLs)
	coverURL := strings.TrimSpace(input.CoverImageURL)
	if coverURL == "" && len(imageURLs) > 0 {
		coverURL = imageURLs[0]
	}

	var publishedAt pgtype.Timestamptz
	if input.PublishedAt != nil {
		publishedAt = pgtype.Timestamptz{Time: input.PublishedAt.UTC(), Valid: true}
	}

	userImgs := cleanURLSlice(input.UserUploadedImageURLs)

	var out presenter.BookItem
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		b, err := qtx.CreateBook(ctx, gen.CreateBookParams{
			Slug:          slug,
			ProductKey:    productKey,
			SourceKey:     strings.TrimSpace(input.SourceKey),
			Name:          name,
			Author:        strings.TrimSpace(input.Author),
			Isbn13:        input.Isbn13,
			Description:   strings.TrimSpace(input.Description),
			CoverImageUrl: coverURL,
			ImageUrls:     imageURLs,
			Publisher:     strings.TrimSpace(input.Publisher),
			Company:       strings.TrimSpace(input.Company),
			Translator:    strings.TrimSpace(input.Translator),
			PageCount:     input.PageCount,
			Size:          strings.TrimSpace(input.Size),
			CoverType:     strings.TrimSpace(input.CoverType),
			PublishedAt:   publishedAt,
			OwnersCount:   1,
		})
		if err != nil {
			return err
		}

		ub, err := qtx.CreateUserBook(ctx, gen.CreateUserBookParams{
			UserID:                userID,
			BookID:                b.ID,
			UserUploadedImageUrls: userImgs,
		})
		if err != nil {
			return err
		}

		if err := s.enqueueSearchUpsert(ctx, tx, b); err != nil {
			return err
		}

		out = presenter.BookItemFromCatalog(b)
		out.ID = ub.ID
		out.OwnerID = userID
		out.UserUploadedImageURLs = ub.UserUploadedImageUrls
		out.CreatedAt = ub.CreatedAt.Time
		return nil
	})
	if err != nil {
		return presenter.BookItem{}, false, apperr.Internal("Không thể tạo sách mới", err)
	}
	return out, true, nil
}

func cleanURLSlice(urls []string) []string {
	out := make([]string, 0, len(urls))
	seen := make(map[string]struct{}, len(urls))
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}
