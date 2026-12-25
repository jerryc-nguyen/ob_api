package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/modules/auth/service"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

type AuthService interface {
	OAuthLogin(ctx context.Context, input service.OAuthLoginInput) (service.AuthResult, error)
	DevLogin(ctx context.Context, input service.DevLoginInput) (service.AuthResult, error)
	Profile(ctx context.Context) (gen.User, error)
}

type AuthHandler struct {
	svc             AuthService
	photoHost       string
	avatarPresenter *mediakit.AvatarPresenter
	log             *slog.Logger
}

func NewAuthHandler(svc AuthService, log *slog.Logger) *AuthHandler {
	return &AuthHandler{svc: svc, log: log}
}

func (h *AuthHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *AuthHandler) SetAvatarPresenter(p *mediakit.AvatarPresenter) {
	h.avatarPresenter = p
}

func (h *AuthHandler) OAuthLogin(c *gin.Context) {
	var req OAuthLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu đăng nhập không hợp lệ", err))
		return
	}

	res, err := h.svc.OAuthLogin(c.Request.Context(), service.OAuthLoginInput{
		Provider:    req.Provider,
		AccessToken: req.AccessToken,
		IDToken:     req.IDToken,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toAuthDataDTO(res, h.photoHost, h.avatarPresenter), "Đăng nhập thành công")
}

func (h *AuthHandler) DevLogin(c *gin.Context) {
	var req DevLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Email không được để trống", err))
		return
	}

	res, err := h.svc.DevLogin(c.Request.Context(), service.DevLoginInput{
		Email: req.Email,
		Name:  req.Name,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toAuthDataDTO(res, h.photoHost, h.avatarPresenter), "Dev login thành công")
}

func (h *AuthHandler) Profile(c *gin.Context) {
	user, err := h.svc.Profile(c.Request.Context())
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toUserDTO(user, h.photoHost, h.avatarPresenter), "OK")
}
