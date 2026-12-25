package handler

import (
	"time"

	"ob_v2/api/internal/modules/auth/service"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/mediakit"
)

type OAuthLoginRequest struct {
	Provider    string `json:"provider" binding:"required,oneof=google_oauth2 facebook"`
	AccessToken string `json:"access_token"`
	IDToken     string `json:"id_token"`
}

type DevLoginRequest struct {
	Email string `json:"email" binding:"required"`
	Name  string `json:"name"`
}

type UserDTO struct {
	ID                  int64     `json:"id"`
	Slug                string    `json:"slug"`
	Email               string    `json:"email"`
	Name                string    `json:"name"`
	AvatarURL           string    `json:"avatar_url"`
	About               string    `json:"about"`
	City                string    `json:"city"`
	Role                string    `json:"role"`
	AvailableBooksCount int32     `json:"available_books_count"`
	CreatedAt           time.Time `json:"created_at"`
}

type AuthDataDTO struct {
	Token string  `json:"token"`
	User  UserDTO `json:"user"`
}

func toUserDTO(u gen.User, photoHost string, avatarPresenter *mediakit.AvatarPresenter) UserDTO {
	var createdAt time.Time
	if u.CreatedAt.Valid {
		createdAt = u.CreatedAt.Time
	}
	avatarURL := mediakit.ResolveURL(photoHost, u.AvatarUrl)
	if avatarPresenter != nil {
		avatarURL = avatarPresenter.Present(u.AvatarUrl)
	}
	return UserDTO{
		ID:                  u.ID,
		Slug:                u.Slug,
		Email:               u.Email,
		Name:                u.Name,
		AvatarURL:           avatarURL,
		About:               u.About,
		City:                u.City,
		Role:                u.Role,
		AvailableBooksCount: u.AvailableBooksCount,
		CreatedAt:           createdAt,
	}
}

func toAuthDataDTO(res service.AuthResult, photoHost string, avatarPresenter *mediakit.AvatarPresenter) AuthDataDTO {
	return AuthDataDTO{
		Token: res.Token,
		User:  toUserDTO(res.User, photoHost, avatarPresenter),
	}
}
