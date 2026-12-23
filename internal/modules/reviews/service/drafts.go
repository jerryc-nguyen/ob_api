package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/contentdoc"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type UpsertDraftInput struct {
	ReviewID    *int64
	Title       string
	Content     string
	ContentHTML string
	ContentJSON json.RawMessage
	VoteStar    int32
}

func (s *Service) cleanupBookDraftInTx(ctx context.Context, qtx gen.Querier, tx pgx.Tx, userID int64, bookID int64) error {
	deletedDraftIDs, err := qtx.DeleteReviewDraftByUserAndBook(ctx, gen.DeleteReviewDraftByUserAndBookParams{
		UserID: userID,
		BookID: &bookID,
	})
	if err != nil {
		return err
	}
	if s.uploadTracker != nil {
		for _, draftID := range deletedDraftIDs {
			if err := s.uploadTracker.SyncAttachments(ctx, tx, userID, "ArticleDraft", draftID, []int64{}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) UpsertReviewDraft(ctx context.Context, bookSlug string, input UpsertDraftInput) (gen.ArticleDraft, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return gen.ArticleDraft{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	if input.VoteStar < 0 || input.VoteStar > 5 {
		return gen.ArticleDraft{}, apperr.Validation("Số sao đánh giá phải từ 0 đến 5", nil)
	}

	title := strings.TrimSpace(input.Title)
	trimmedJSON := bytes.TrimSpace(input.ContentJSON)
	hasContentJSON := len(trimmedJSON) > 0

	var content string
	var contentJSONBytes []byte
	var uploadIDs []int64

	if hasContentJSON {
		parsed, err := contentdoc.ValidateAndParse(trimmedJSON)
		if err != nil {
			return gen.ArticleDraft{}, apperr.Validation("Nội dung content_json không hợp lệ", err)
		}
		content = parsed.PlainText
		contentJSONBytes = trimmedJSON
		uploadIDs = parsed.UploadIDs
	} else {
		content = strings.TrimSpace(input.Content)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, strings.TrimSpace(bookSlug))
	if err != nil {
		return gen.ArticleDraft{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	contentHTML := strings.TrimSpace(input.ContentHTML)
	if contentHTML == "" {
		contentHTML = content
	}

	var reviewID *int64
	if input.ReviewID != nil && *input.ReviewID > 0 {
		reviewID = input.ReviewID
	}

	var draft gen.ArticleDraft
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		d, err := qtx.UpsertReviewDraft(ctx, gen.UpsertReviewDraftParams{
			UserID:      actor.UserID,
			BookID:      &book.ID,
			ReviewID:    reviewID,
			Title:       title,
			Content:     content,
			ContentHtml: contentHTML,
			ContentJson: contentJSONBytes,
			VoteStar:    input.VoteStar,
		})
		if err != nil {
			return err
		}
		draft = d

		if s.uploadTracker != nil {
			if err := s.uploadTracker.SyncAttachments(ctx, tx, actor.UserID, "ArticleDraft", d.ID, uploadIDs); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if _, isApp := apperr.As(err); isApp {
			return gen.ArticleDraft{}, err
		}
		return gen.ArticleDraft{}, apperr.Internal("Không thể lưu bản nháp", err)
	}

	return draft, nil
}

func (s *Service) DeleteDraft(ctx context.Context, draftID int64) error {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	existing, err := s.queries.GetArticleDraftByID(ctx, draftID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Không tìm thấy bản nháp", err)
		}
		return apperr.Internal("Không thể tải bản nháp", err)
	}
	if existing.UserID != actor.UserID {
		return apperr.Forbidden("Bạn không có quyền xóa bản nháp này", nil)
	}

	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		if s.uploadTracker != nil {
			if err := s.uploadTracker.SyncAttachments(ctx, tx, actor.UserID, "ArticleDraft", draftID, []int64{}); err != nil {
				return err
			}
		}

		deleted, err := qtx.DeleteArticleDraftByID(ctx, gen.DeleteArticleDraftByIDParams{
			ID:     draftID,
			UserID: actor.UserID,
		})
		if err != nil {
			return err
		}
		if deleted == 0 {
			return apperr.NotFound("Không tìm thấy bản nháp", nil)
		}
		return nil
	})
	if err != nil {
		if _, isApp := apperr.As(err); isApp {
			return err
		}
		return apperr.Internal("Không thể xóa bản nháp", err)
	}
	return nil
}
