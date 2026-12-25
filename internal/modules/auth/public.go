package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/mediakit"
)

type PublicUserReader struct {
	queries         gen.Querier
	photoHost       string
	avatarPresenter *mediakit.AvatarPresenter
}

func NewPublicUserReader(queries gen.Querier) *PublicUserReader {
	return &PublicUserReader{queries: queries}
}

func (r *PublicUserReader) SetPhotoHost(host string) {
	r.photoHost = host
}

func (r *PublicUserReader) SetAvatarPresenter(p *mediakit.AvatarPresenter) {
	r.avatarPresenter = p
}

func (r *PublicUserReader) GetByID(ctx context.Context, id int64) (contracts.UserSummary, error) {
	u, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.UserSummary{}, apperr.NotFound("Không tìm thấy người dùng", err)
		}
		return contracts.UserSummary{}, err
	}
	return r.toUserSummary(u), nil
}

func (r *PublicUserReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	if len(ids) == 0 {
		return map[int64]contracts.UserSummary{}, nil
	}

	users, err := r.queries.GetUsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	out := make(map[int64]contracts.UserSummary, len(users))
	for _, u := range users {
		out[u.ID] = r.toUserSummary(u)
	}
	return out, nil
}

func (r *PublicUserReader) GetBySlug(ctx context.Context, slug string) (contracts.UserSummary, error) {
	u, err := r.queries.GetUserBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.UserSummary{}, apperr.NotFound("Không tìm thấy người dùng", err)
		}
		return contracts.UserSummary{}, err
	}
	return r.toUserSummary(u), nil
}

func (r *PublicUserReader) SearchByQuery(ctx context.Context, query string, limit int32) ([]contracts.UserSummary, error) {
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	users, err := r.queries.SearchUsersByQuery(ctx, gen.SearchUsersByQueryParams{
		Query:      query,
		LimitCount: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]contracts.UserSummary, 0, len(users))
	for _, u := range users {
		out = append(out, r.toUserSummary(u))
	}
	return out, nil
}

func (r *PublicUserReader) GetBySlugs(ctx context.Context, slugs []string) (map[string]contracts.UserSummary, error) {
	if len(slugs) == 0 {
		return map[string]contracts.UserSummary{}, nil
	}
	users, err := r.queries.GetUsersBySlugs(ctx, slugs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]contracts.UserSummary, len(users))
	for _, u := range users {
		out[u.Slug] = r.toUserSummary(u)
	}
	return out, nil
}

func (r *PublicUserReader) toUserSummary(u gen.User) contracts.UserSummary {
	avatarURL := mediakit.ResolveURL(r.photoHost, u.AvatarUrl)
	if r.avatarPresenter != nil {
		avatarURL = r.avatarPresenter.Present(u.AvatarUrl)
	}
	return contracts.UserSummary{
		ID:                  u.ID,
		Name:                u.Name,
		Slug:                u.Slug,
		AvatarURL:           avatarURL,
		Email:               u.Email,
		About:               u.About,
		City:                u.City,
		Role:                u.Role,
		AvailableBooksCount: u.AvailableBooksCount,
		CreatedAt:           u.CreatedAt.Time,
	}
}
