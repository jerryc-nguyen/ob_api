package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
)

const unauthorizedMessage = "Bạn cần đăng nhập để tiếp tục"

func extractToken(c *gin.Context) string {
	authHeader := c.GetHeader("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	}
	return strings.TrimSpace(c.GetHeader("X-Api-Token"))
}

func OptionalAuth(verifier contracts.TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)
		if token != "" && verifier != nil {
			if actor, err := verifier.Verify(token); err == nil && actor.UserID > 0 {
				ctx := contracts.WithActor(c.Request.Context(), actor)
				ctx = logger.WithUserID(ctx, actor.UserID)
				c.Request = c.Request.WithContext(ctx)
			}
		}
		c.Next()
	}
}

func RequireAuth(verifier contracts.TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := extractToken(c)
		if token == "" || verifier == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, httpkit.Response[any]{
				Status:  false,
				Code:    http.StatusUnauthorized,
				Data:    nil,
				Message: unauthorizedMessage,
			})
			return
		}

		actor, err := verifier.Verify(token)
		if err != nil || actor.UserID <= 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, httpkit.Response[any]{
				Status:  false,
				Code:    http.StatusUnauthorized,
				Data:    nil,
				Message: unauthorizedMessage,
			})
			return
		}

		ctx := contracts.WithActor(c.Request.Context(), actor)
		ctx = logger.WithUserID(ctx, actor.UserID)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
