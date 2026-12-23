package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/uploads/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

const (
	MaxUploadSize int64 = 10 * 1024 * 1024 // 10 MB
	PresignTTL          = 300 * time.Second
)

var allowedFolders = map[string]bool{
	"review_images": true,
}

var allowedContentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// Presigner generates presigned S3 PUT URLs for client-side direct uploads.
type Presigner interface {
	PresignPutObject(ctx context.Context, key, contentType string, expires time.Duration) (string, error)
}

type Service struct {
	queries    gen.Querier
	withTx     func(pgx.Tx) gen.Querier
	presigner  Presigner
	publicHost string
}

func New(queries gen.Querier, withTx func(pgx.Tx) gen.Querier, presigner Presigner, publicHost string) *Service {
	return &Service{
		queries:    queries,
		withTx:     withTx,
		presigner:  presigner,
		publicHost: strings.TrimRight(strings.TrimSpace(publicHost), "/"),
	}
}

type SignS3Input struct {
	Folder      string
	FileName    string
	ContentType string
	FileSize    int64
}

type SignS3Result struct {
	S3Key     string            `json:"s3_key"`
	S3URL     string            `json:"s3_url"`
	SignedURL string            `json:"signed_url"`
	Headers   map[string]string `json:"headers"`
}

func (s *Service) SignS3(ctx context.Context, input SignS3Input) (SignS3Result, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return SignS3Result{}, apperr.Unauthorized("Bạn cần đăng nhập để tải ảnh lên", nil)
	}

	if s.presigner == nil || s.publicHost == "" {
		return SignS3Result{}, apperr.ServiceUnavailable("Dịch vụ tải ảnh chưa được cấu hình", nil)
	}

	folder := strings.TrimSpace(input.Folder)
	if !allowedFolders[folder] {
		return SignS3Result{}, apperr.Validation("Thư mục tải ảnh không hợp lệ", nil)
	}

	contentType := strings.TrimSpace(input.ContentType)
	ext, ok := allowedContentTypes[contentType]
	if !ok {
		return SignS3Result{}, apperr.Validation("Định dạng ảnh không được hỗ trợ", nil)
	}

	if input.FileSize <= 0 || input.FileSize > MaxUploadSize {
		return SignS3Result{}, apperr.Validation("Kích thước ảnh phải lớn hơn 0 và tối đa 10MB", nil)
	}

	randSuffix, err := randomHex(3)
	if err != nil {
		return SignS3Result{}, apperr.Internal("Không thể tạo mã định danh ảnh", err)
	}

	base := sanitizeBaseName(input.FileName)
	key := fmt.Sprintf("ob/%d/%s/%s_%s%s", actor.UserID, folder, base, randSuffix, ext)

	signedURL, err := s.presigner.PresignPutObject(ctx, key, contentType, PresignTTL)
	if err != nil {
		return SignS3Result{}, apperr.Internal("Không thể tạo URL tải ảnh", err)
	}

	return SignS3Result{
		S3Key:     key,
		S3URL:     s.publicHost + "/" + key,
		SignedURL: signedURL,
		Headers: map[string]string{
			"Content-Type": contentType,
			"x-amz-acl":    "public-read",
		},
	}, nil
}

type TrackUploadedURLInput struct {
	S3Key       string
	S3URL       string
	FileName    string
	FileSize    int64
	ContentType string
	Width       int32
	Height      int32
}

type TrackUploadedURLResult struct {
	ID     int64  `json:"id"`
	S3Key  string `json:"s3_key"`
	S3URL  string `json:"s3_url"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
}

func (s *Service) TrackUploadedURL(ctx context.Context, input TrackUploadedURLInput) (TrackUploadedURLResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return TrackUploadedURLResult{}, apperr.Unauthorized("Bạn cần đăng nhập để lưu thông tin ảnh", nil)
	}

	if s.publicHost == "" {
		return TrackUploadedURLResult{}, apperr.ServiceUnavailable("Dịch vụ tải ảnh chưa được cấu hình", nil)
	}

	s3Key := strings.TrimSpace(input.S3Key)
	expectedPrefix := fmt.Sprintf("ob/%d/", actor.UserID)
	if !strings.HasPrefix(s3Key, expectedPrefix) {
		return TrackUploadedURLResult{}, apperr.Forbidden("s3_key không thuộc về người dùng hiện tại", nil)
	}

	expectedURL := s.publicHost + "/" + s3Key
	if strings.TrimSpace(input.S3URL) != expectedURL {
		return TrackUploadedURLResult{}, apperr.Validation("s3_url không khớp với máy chủ lưu trữ", nil)
	}

	rest := strings.TrimPrefix(s3Key, expectedPrefix)
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) < 2 || !allowedFolders[parts[0]] || strings.TrimSpace(parts[1]) == "" {
		return TrackUploadedURLResult{}, apperr.Validation("s3_key không hợp lệ", nil)
	}
	folder := parts[0]

	if input.FileSize < 0 || input.FileSize > MaxUploadSize {
		return TrackUploadedURLResult{}, apperr.Validation("Kích thước ảnh không hợp lệ", nil)
	}

	contentType := strings.TrimSpace(input.ContentType)
	if contentType != "" {
		if _, ok := allowedContentTypes[contentType]; !ok {
			return TrackUploadedURLResult{}, apperr.Validation("Định dạng ảnh không được hỗ trợ", nil)
		}
	}

	if input.Width < 0 || input.Height < 0 {
		return TrackUploadedURLResult{}, apperr.Validation("Kích thước chiều ảnh không hợp lệ", nil)
	}

	row, err := s.queries.UpsertUploadedImage(ctx, gen.UpsertUploadedImageParams{
		UserID:      actor.UserID,
		Folder:      folder,
		S3Key:       s3Key,
		S3Url:       expectedURL,
		FileName:    strings.TrimSpace(input.FileName),
		FileSize:    input.FileSize,
		ContentType: contentType,
		Width:       input.Width,
		Height:      input.Height,
	})
	if err != nil {
		return TrackUploadedURLResult{}, apperr.Internal("Không thể lưu thông tin ảnh đã tải lên", err)
	}

	return TrackUploadedURLResult{
		ID:     row.ID,
		S3Key:  row.S3Key,
		S3URL:  row.S3Url,
		Width:  row.Width,
		Height: row.Height,
	}, nil
}

func (s *Service) SyncAttachments(ctx context.Context, tx pgx.Tx, userID int64, attachableType string, attachableID int64, uploadIDs []int64) error {
	q := s.queries
	if tx != nil && s.withTx != nil {
		q = s.withTx(tx)
	}

	uniqueIDs := dedupePositiveIDs(uploadIDs)
	if len(uniqueIDs) > 0 {
		if err := q.AttachUploadedImages(ctx, gen.AttachUploadedImagesParams{
			UserID:         userID,
			AttachableType: &attachableType,
			AttachableID:   &attachableID,
			Column4:        uniqueIDs,
		}); err != nil {
			return apperr.Internal("Không thể gắn ảnh vào nội dung", err)
		}
	}

	if err := q.MarkOrphanedUploadedImages(ctx, gen.MarkOrphanedUploadedImagesParams{
		UserID:         userID,
		AttachableType: &attachableType,
		AttachableID:   &attachableID,
		Column4:        uniqueIDs,
	}); err != nil {
		return apperr.Internal("Không thể cập nhật trạng thái ảnh", err)
	}

	return nil
}

func dedupePositiveIDs(ids []int64) []int64 {
	// Always return a non-nil slice so PostgreSQL `NOT (id = ANY($4::bigint[]))` never sees NULL.
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sanitizeBaseName(fileName string) string {
	base := filepath.Base(strings.TrimSpace(fileName))
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}

	var b strings.Builder
	b.Grow(len(base))
	lastUnderscore := false
	for _, r := range base {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-':
			b.WriteRune(unicode.ToLower(r))
			lastUnderscore = false
		default:
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
		if b.Len() >= 64 {
			break
		}
	}

	cleaned := strings.Trim(b.String(), "_-")
	if cleaned == "" {
		return "image"
	}
	return cleaned
}
