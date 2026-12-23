package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type DevLoginInput struct {
	Email string
	Name  string
}

func (s *Service) DevLogin(ctx context.Context, input DevLoginInput) (AuthResult, error) {
	if s.appEnv != "development" && s.appEnv != "test" {
		return AuthResult{}, apperr.Forbidden("Dev login chỉ hoạt động ở môi trường development/test", nil)
	}

	email := strings.TrimSpace(strings.ToLower(input.Email))
	if email == "" {
		return AuthResult{}, apperr.Validation("Email không được để trống", nil)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	var user gen.User
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		u, err := qtx.GetUserByLowerEmail(ctx, email)
		if err == nil {
			user = u
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		user, err = qtx.CreateUser(ctx, gen.CreateUserParams{
			Email: email,
			Name:  name,
			Slug:  generateUserSlug(name),
			Role:  "owner",
		})
		if err != nil {
			return err
		}
		if err := s.enqueueSearchUpsert(ctx, tx, user); err != nil {
			return err
		}

		var uidBytes [16]byte
		_, _ = rand.Read(uidBytes[:])
		_, err = qtx.CreateOAuthAccount(ctx, gen.CreateOAuthAccountParams{
			UserID:    user.ID,
			Provider:  "dev",
			Uid:       hex.EncodeToString(uidBytes[:]),
			Email:     email,
			OauthName: name,
		})
		return err
	})
	if err != nil {
		return AuthResult{}, apperr.Internal("Không thể đăng nhập dev", err)
	}

	token, err := s.jwt.Encode(user.ID, user.Role)
	if err != nil {
		return AuthResult{}, apperr.Internal("Không thể tạo token", err)
	}

	return AuthResult{Token: token, User: user}, nil
}
