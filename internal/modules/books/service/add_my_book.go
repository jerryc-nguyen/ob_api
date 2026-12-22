package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type AddMyBookInput struct {
	ProductKey  string
	Name        string
	Author      string
	Description string
	Isbn13      *int64
}

func (s *Service) AddMyBook(ctx context.Context, input AddMyBookInput) (BookItem, bool, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return BookItem{}, false, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	if strings.TrimSpace(input.ProductKey) != "" {
		return s.addFromCatalog(ctx, actor.UserID, input)
	}
	return s.createNewBook(ctx, actor.UserID, input)
}

func (s *Service) addFromCatalog(ctx context.Context, userID int64, input AddMyBookInput) (BookItem, bool, error) {
	key := strings.TrimSpace(input.ProductKey)
	book, err := s.queries.GetBookByProductKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return BookItem{}, false, apperr.NotFound("Không tìm thấy sách trong catalog", err)
		}
		return BookItem{}, false, apperr.Internal("Không thể tìm sách", err)
	}

	existing, err := s.queries.GetActiveUserBookByUserAndBook(ctx, gen.GetActiveUserBookByUserAndBookParams{
		UserID: userID,
		BookID: book.ID,
	})
	if err == nil {
		return BookItem{
			ID:            existing.UserBookID,
			BookID:        existing.BookID,
			Slug:          existing.Slug,
			ProductKey:    existing.ProductKey,
			Name:          coalesceStr(existing.CustomName, existing.Name),
			Author:        coalesceStr(existing.CustomAuthor, existing.Author),
			Isbn13:        existing.Isbn13,
			Description:   coalesceStr(existing.CustomDescription, existing.Description),
			CoverImageURL: existing.CoverImageUrl,
			RatingAverage: existing.RatingAverage,
			RatingCount:   existing.RatingCount,
			OwnerID:       existing.UserID,
			OwnersCount:   existing.OwnersCount,
			CreatedAt:     existing.UserBookCreatedAt.Time,
		}, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return BookItem{}, false, apperr.Internal("Không thể kiểm tra thư viện", err)
	}

	var out BookItem
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		var cName, cAuthor, cDesc *string
		if v := strings.TrimSpace(input.Name); v != "" {
			cName = &v
		}
		if v := strings.TrimSpace(input.Author); v != "" {
			cAuthor = &v
		}
		if v := strings.TrimSpace(input.Description); v != "" {
			cDesc = &v
		}

		ub, err := qtx.CreateUserBook(ctx, gen.CreateUserBookParams{
			UserID:            userID,
			BookID:            book.ID,
			CustomName:        cName,
			CustomAuthor:      cAuthor,
			CustomDescription: cDesc,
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

		out = BookItem{
			ID:            ub.ID,
			BookID:        updatedBook.ID,
			Slug:          updatedBook.Slug,
			ProductKey:    updatedBook.ProductKey,
			Name:          coalesceStr(ub.CustomName, updatedBook.Name),
			Author:        coalesceStr(ub.CustomAuthor, updatedBook.Author),
			Isbn13:        updatedBook.Isbn13,
			Description:   coalesceStr(ub.CustomDescription, updatedBook.Description),
			CoverImageURL: updatedBook.CoverImageUrl,
			RatingAverage: updatedBook.RatingAverage,
			RatingCount:   updatedBook.RatingCount,
			OwnerID:       userID,
			OwnersCount:   updatedBook.OwnersCount,
			CreatedAt:     ub.CreatedAt.Time,
		}
		return nil
	})
	if err != nil {
		return BookItem{}, false, apperr.Internal("Không thể thêm sách vào thư viện", err)
	}
	return out, true, nil
}

func (s *Service) createNewBook(ctx context.Context, userID int64, input AddMyBookInput) (BookItem, bool, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return BookItem{}, false, apperr.Validation("Tên sách không được để trống", nil)
	}

	key := generateBookKey(name)
	var out BookItem
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		b, err := qtx.CreateBook(ctx, gen.CreateBookParams{
			Slug:        key,
			ProductKey:  key,
			Name:        name,
			Author:      strings.TrimSpace(input.Author),
			Isbn13:      input.Isbn13,
			Description: strings.TrimSpace(input.Description),
			OwnersCount: 1,
		})
		if err != nil {
			return err
		}

		ub, err := qtx.CreateUserBook(ctx, gen.CreateUserBookParams{
			UserID: userID,
			BookID: b.ID,
		})
		if err != nil {
			return err
		}

		if err := s.enqueueSearchUpsert(ctx, tx, b); err != nil {
			return err
		}

		out = BookItem{
			ID:            ub.ID,
			BookID:        b.ID,
			Slug:          b.Slug,
			ProductKey:    b.ProductKey,
			Name:          b.Name,
			Author:        b.Author,
			Isbn13:        b.Isbn13,
			Description:   b.Description,
			CoverImageURL: b.CoverImageUrl,
			RatingAverage: b.RatingAverage,
			RatingCount:   b.RatingCount,
			OwnerID:       userID,
			OwnersCount:   b.OwnersCount,
			CreatedAt:     ub.CreatedAt.Time,
		}
		return nil
	})
	if err != nil {
		return BookItem{}, false, apperr.Internal("Không thể tạo sách mới", err)
	}
	return out, true, nil
}
