package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

func (s *Service) Profile(ctx context.Context) (gen.User, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return gen.User{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	user, err := s.queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return gen.User{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", err)
		}
		return gen.User{}, apperr.Internal("Không thể tải thông tin người dùng", err)
	}

	return user, nil
}
