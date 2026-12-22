package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *AuthHandler, verifier contracts.TokenVerifier, appEnv string) {
	authGroup := v1.Group("/auth")
	{
		authGroup.POST("/oauth", h.OAuthLogin)
		if appEnv == "development" || appEnv == "test" {
			authGroup.POST("/dev_login", h.DevLogin)
		}
		authGroup.GET("/profile", middleware.OptionalAuth(verifier), h.Profile)
	}
}
