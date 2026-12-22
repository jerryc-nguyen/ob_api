package middleware_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

type stubVerifier struct{}

func (s stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "valid-token" {
		return contracts.Actor{UserID: 42, Role: "owner"}, nil
	}
	return contracts.Actor{}, errors.New("invalid token")
}

func TestAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("RequireAuth rejects missing token with 401", func(t *testing.T) {
		r := gin.New()
		r.GET("/protected", middleware.RequireAuth(stubVerifier{}), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/protected", nil))

		require.Equal(t, http.StatusUnauthorized, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, false, body["status"])
		require.Equal(t, "Bạn cần đăng nhập để tiếp tục", body["message"])
	})

	t.Run("RequireAuth accepts Bearer token", func(t *testing.T) {
		r := gin.New()
		var gotActor contracts.Actor
		r.GET("/protected", middleware.RequireAuth(stubVerifier{}), func(c *gin.Context) {
			actor, ok := contracts.ActorFromContext(c.Request.Context())
			require.True(t, ok)
			gotActor = actor
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, int64(42), gotActor.UserID)
	})

	t.Run("RequireAuth falls back to X-Api-Token", func(t *testing.T) {
		r := gin.New()
		r.GET("/protected", middleware.RequireAuth(stubVerifier{}), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("X-Api-Token", "valid-token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("OptionalAuth allows missing token without actor", func(t *testing.T) {
		r := gin.New()
		r.GET("/optional", middleware.OptionalAuth(stubVerifier{}), func(c *gin.Context) {
			_, ok := contracts.ActorFromContext(c.Request.Context())
			require.False(t, ok)
			c.Status(http.StatusOK)
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/optional", nil))
		require.Equal(t, http.StatusOK, w.Code)
	})
}
