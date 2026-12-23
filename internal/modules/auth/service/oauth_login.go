package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type OAuthLoginInput struct {
	Provider    string
	AccessToken string
	IDToken     string
}

func (s *Service) OAuthLogin(ctx context.Context, input OAuthLoginInput) (AuthResult, error) {
	verified, err := s.oauthVerifier.Verify(ctx, input.Provider, input.AccessToken, input.IDToken)
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return AuthResult{}, err
		}
		return AuthResult{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}

	var user gen.User
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		email := strings.TrimSpace(strings.ToLower(verified.Email))
		name := strings.TrimSpace(verified.Name)
		if name == "" && email != "" {
			name = strings.Split(email, "@")[0]
		}
		if name == "" {
			name = "Reader"
		}

		oa, err := qtx.GetOAuthAccountByProviderUID(ctx, gen.GetOAuthAccountByProviderUIDParams{
			Provider: verified.Provider,
			Uid:      verified.UID,
		})
		if err == nil {
			user, err = qtx.GetUserByID(ctx, oa.UserID)
			if err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		} else {
			var foundExisting bool
			if email != "" {
				u, err := qtx.GetUserByLowerEmail(ctx, email)
				if err == nil {
					user = u
					foundExisting = true
				} else if !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
			}

			if !foundExisting {
				user, err = qtx.CreateUser(ctx, gen.CreateUserParams{
					Email:     email,
					Name:      name,
					Slug:      generateUserSlug(name),
					AvatarUrl: verified.Avatar,
					Role:      "owner",
				})
				if err != nil {
					return err
				}
				if err := s.enqueueSearchUpsert(ctx, tx, user); err != nil {
					return err
				}
			}

			if _, err := qtx.CreateOAuthAccount(ctx, gen.CreateOAuthAccountParams{
				UserID:      user.ID,
				Provider:    verified.Provider,
				Uid:         verified.UID,
				Email:       email,
				OauthName:   name,
				OauthAvatar: verified.Avatar,
			}); err != nil {
				return err
			}
		}

		user, err = qtx.TouchUserSignIn(ctx, user.ID)
		return err
	})
	if err != nil {
		return AuthResult{}, apperr.Internal("Không thể đăng nhập lúc này", err)
	}

	token, err := s.jwt.Encode(user.ID, user.Role)
	if err != nil {
		return AuthResult{}, apperr.Internal("Không thể tạo token", err)
	}

	return AuthResult{Token: token, User: user}, nil
}
