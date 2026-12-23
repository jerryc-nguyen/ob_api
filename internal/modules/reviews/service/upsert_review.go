package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/contentdoc"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/db"
)

type CreateReviewInput struct {
	BookSlug    string
	ProductKey  string
	BookID      *int64
	Title       string
	Content     string
	ContentHTML string
	ContentJSON json.RawMessage
	VoteStar    int32
	Status      string
}

type UpdateReviewInput struct {
	Title       *string
	Content     *string
	ContentHTML *string
	ContentJSON json.RawMessage
	VoteStar    *int32
	Status      *string
}

func enqueueReviewRatingChanged(ctx context.Context, jobInserter JobInserter, tx pgx.Tx, bookID int64) error {
	return jobInserter.InsertTx(ctx, tx, contracts.ReviewRatingChangedArgs{
		BookID: bookID,
	}, &river.InsertOpts{
		Queue: contracts.QueueRating,
		UniqueOpts: river.UniqueOpts{
			ByArgs:   true,
			ByPeriod: 5 * time.Second,
		},
	})
}

func (s *Service) CreateReview(ctx context.Context, input CreateReviewInput) (ReviewHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ReviewHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "published"
	}
	if status != "draft" && status != "published" {
		return ReviewHydrated{}, apperr.Validation("Trạng thái review không hợp lệ", nil)
	}
	if input.VoteStar < 0 || input.VoteStar > 5 {
		return ReviewHydrated{}, apperr.Validation("Số sao đánh giá phải từ 0 đến 5", nil)
	}

	title := strings.TrimSpace(input.Title)
	trimmedJSON := bytes.TrimSpace(input.ContentJSON)
	hasContentJSON := len(trimmedJSON) > 0

	var content string
	var hasContent bool
	var contentJSONBytes []byte
	var uploadIDs []int64

	if hasContentJSON {
		parsed, err := contentdoc.ValidateAndParse(trimmedJSON)
		if err != nil {
			return ReviewHydrated{}, apperr.Validation("Nội dung content_json không hợp lệ", err)
		}
		content = parsed.PlainText
		hasContent = parsed.HasContent
		contentJSONBytes = trimmedJSON
		uploadIDs = parsed.UploadIDs
	} else {
		content = strings.TrimSpace(input.Content)
		hasContent = content != ""
	}

	if status == "published" {
		if !hasContent {
			return ReviewHydrated{}, apperr.Validation("Nội dung review không được để trống", nil)
		}
		if input.VoteStar < 1 || input.VoteStar > 5 {
			return ReviewHydrated{}, apperr.Validation("Số sao đánh giá phải từ 1 đến 5", nil)
		}
	} else if title == "" && !hasContent {
		return ReviewHydrated{}, apperr.Validation("Bản nháp cần có tiêu đề hoặc nội dung", nil)
	}

	lookupKey := strings.TrimSpace(input.BookSlug)
	if lookupKey == "" {
		lookupKey = strings.TrimSpace(input.ProductKey)
	}
	if lookupKey == "" && input.BookID != nil && *input.BookID > 0 {
		lookupKey = strconv.FormatInt(*input.BookID, 10)
	}
	if lookupKey == "" {
		return ReviewHydrated{}, apperr.NotFound("Không tìm thấy sách", nil)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, lookupKey)
	if err != nil {
		return ReviewHydrated{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	contentHTML := strings.TrimSpace(input.ContentHTML)
	if contentHTML == "" {
		contentHTML = content
	}

	var publishedAt pgtype.Timestamptz
	if status == "published" {
		publishedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}

	var created gen.Review
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		r, err := qtx.CreateReview(ctx, gen.CreateReviewParams{
			UserID:          actor.UserID,
			BookID:          book.ID,
			ProductKey:      book.ProductKey,
			Title:           title,
			Content:         content,
			ContentHtml:     contentHTML,
			ContentJson:     contentJSONBytes,
			VoteStar:        input.VoteStar,
			ConfirmedOrigin: true,
			Status:          status,
			PublishedAt:     publishedAt,
		})
		if err != nil {
			return err
		}
		created = r

		if hasContentJSON && s.uploadTracker != nil {
			if err := s.uploadTracker.SyncAttachments(ctx, tx, actor.UserID, "Review", r.ID, uploadIDs); err != nil {
				return err
			}
		}

		if status == "published" {
			return enqueueReviewRatingChanged(ctx, s.jobInserter, tx, book.ID)
		}
		return nil
	})
	if err != nil {
		if _, isApp := apperr.As(err); isApp {
			return ReviewHydrated{}, err
		}
		if db.IsUniqueViolation(err) {
			return ReviewHydrated{}, apperr.Conflict("Bạn đã có bài review cho cuốn sách này", err)
		}
		return ReviewHydrated{}, apperr.Internal("Không thể đăng review", err)
	}

	hydrated, err := s.hydrateReviews(ctx, []gen.Review{created})
	if err != nil || len(hydrated) == 0 {
		return ReviewHydrated{Review: created}, err
	}
	return hydrated[0], nil
}

func (s *Service) UpdateReview(ctx context.Context, reviewID int64, input UpdateReviewInput) (ReviewHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ReviewHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	existing, err := s.queries.GetActiveReviewByID(ctx, reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ReviewHydrated{}, apperr.NotFound("Không tìm thấy review", err)
		}
		return ReviewHydrated{}, apperr.Internal("Không thể tải review", err)
	}
	if existing.UserID != actor.UserID {
		return ReviewHydrated{}, apperr.Forbidden("Bạn không có quyền sửa review này", nil)
	}

	existingStatus := existing.Status
	if existingStatus == "" {
		existingStatus = "published"
	}
	targetStatus := existingStatus
	if input.Status != nil {
		st := strings.TrimSpace(*input.Status)
		if st != "draft" && st != "published" {
			return ReviewHydrated{}, apperr.Validation("Trạng thái review không hợp lệ", nil)
		}
		targetStatus = st
	}

	effectiveVoteStar := existing.VoteStar
	if input.VoteStar != nil {
		if *input.VoteStar < 0 || *input.VoteStar > 5 {
			return ReviewHydrated{}, apperr.Validation("Số sao đánh giá phải từ 0 đến 5", nil)
		}
		effectiveVoteStar = *input.VoteStar
	}

	trimmedJSON := bytes.TrimSpace(input.ContentJSON)
	hasContentJSON := len(trimmedJSON) > 0

	var content *string
	var contentHTML *string
	var contentJSONBytes []byte
	var uploadIDs []int64
	effectiveHasContent := strings.TrimSpace(existing.Content) != ""
	if !effectiveHasContent && len(bytes.TrimSpace(existing.ContentJson)) > 0 {
		if parsed, err := contentdoc.ValidateAndParse(existing.ContentJson); err == nil && parsed.HasContent {
			effectiveHasContent = true
		}
	}

	if hasContentJSON {
		parsed, err := contentdoc.ValidateAndParse(trimmedJSON)
		if err != nil {
			return ReviewHydrated{}, apperr.Validation("Nội dung content_json không hợp lệ", err)
		}
		plain := parsed.PlainText
		content = &plain
		contentJSONBytes = trimmedJSON
		uploadIDs = parsed.UploadIDs
		effectiveHasContent = parsed.HasContent

		if input.ContentHTML != nil && strings.TrimSpace(*input.ContentHTML) != "" {
			h := strings.TrimSpace(*input.ContentHTML)
			contentHTML = &h
		} else {
			contentHTML = &plain
		}
	} else if input.Content != nil {
		trimmed := strings.TrimSpace(*input.Content)
		content = &trimmed
		effectiveHasContent = trimmed != ""
		if input.ContentHTML != nil && strings.TrimSpace(*input.ContentHTML) != "" {
			h := strings.TrimSpace(*input.ContentHTML)
			contentHTML = &h
		} else {
			contentHTML = &trimmed
		}
	} else if input.ContentHTML != nil {
		h := strings.TrimSpace(*input.ContentHTML)
		contentHTML = &h
	}

	if targetStatus == "published" {
		if !effectiveHasContent {
			return ReviewHydrated{}, apperr.Validation("Nội dung review không được để trống", nil)
		}
		if effectiveVoteStar < 1 || effectiveVoteStar > 5 {
			return ReviewHydrated{}, apperr.Validation("Số sao đánh giá phải từ 1 đến 5", nil)
		}
	}

	var publishedAt pgtype.Timestamptz
	if targetStatus == "published" && !existing.PublishedAt.Valid {
		publishedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}

	var updated gen.Review
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		r, err := qtx.UpdateReview(ctx, gen.UpdateReviewParams{
			ID:          reviewID,
			Title:       input.Title,
			Content:     content,
			ContentHtml: contentHTML,
			ContentJson: contentJSONBytes,
			VoteStar:    input.VoteStar,
			Status:      input.Status,
			PublishedAt: publishedAt,
		})
		if err != nil {
			return err
		}
		updated = r

		if hasContentJSON && s.uploadTracker != nil {
			if err := s.uploadTracker.SyncAttachments(ctx, tx, actor.UserID, "Review", updated.ID, uploadIDs); err != nil {
				return err
			}
		}

		if existingStatus == "published" || targetStatus == "published" {
			return enqueueReviewRatingChanged(ctx, s.jobInserter, tx, existing.BookID)
		}
		return nil
	})
	if err != nil {
		if _, isApp := apperr.As(err); isApp {
			return ReviewHydrated{}, err
		}
		return ReviewHydrated{}, apperr.Internal("Không thể cập nhật review", err)
	}

	hydrated, err := s.hydrateReviews(ctx, []gen.Review{updated})
	if err != nil || len(hydrated) == 0 {
		return ReviewHydrated{Review: updated}, err
	}
	return hydrated[0], nil
}
