package bookmark

import (
	"context"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/apperr"
)

type Service struct {
	shelfToggler contracts.ShelfToggler
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) SetShelfToggler(t contracts.ShelfToggler) {
	s.shelfToggler = t
}

func (s *Service) Toggle(ctx context.Context, bookID int64, shelfSlug string) (contracts.ShelfToggleResult, error) {
	if s.shelfToggler == nil {
		return contracts.ShelfToggleResult{}, apperr.Internal("Chức năng lưu sách chưa sẵn sàng", nil)
	}
	slug := strings.TrimSpace(shelfSlug)
	if slug == "" || bookID <= 0 {
		return contracts.ShelfToggleResult{}, apperr.Validation("Thông tin lưu sách không hợp lệ", nil)
	}
	return s.shelfToggler.ToggleBook(ctx, slug, bookID)
}
