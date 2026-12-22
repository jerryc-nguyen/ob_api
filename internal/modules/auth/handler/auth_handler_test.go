package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/handler"
	"ob_v2/api/internal/modules/auth/service"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/logger"
)

type stubAuthService struct{}

func (s stubAuthService) OAuthLogin(ctx context.Context, input service.OAuthLoginInput) (service.AuthResult, error) {
	return service.AuthResult{
		Token: "jwt-token",
		User: gen.User{
			ID:        1,
			Slug:      "reader-1",
			Email:     "reader@example.com",
			Name:      "Reader",
			AvatarUrl: "https://example.com/a.png",
			Role:      "owner",
			CreatedAt: pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
	}, nil
}

func (s stubAuthService) DevLogin(ctx context.Context, input service.DevLoginInput) (service.AuthResult, error) {
	return service.AuthResult{
		Token: "dev-jwt-token",
		User: gen.User{
			ID:    2,
			Slug:  "dev-2",
			Email: input.Email,
			Name:  input.Name,
			Role:  "owner",
		},
	}, nil
}

func (s stubAuthService) Profile(ctx context.Context) (gen.User, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return gen.User{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}
	return gen.User{ID: actor.UserID, Email: "reader@example.com", Name: "Reader", Role: "owner"}, nil
}

type stubVerifier struct{}

func (s stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupRouter(appEnv string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewAuthHandler(stubAuthService{}, logger.New("test"))
	handler.RegisterRoutes(v1, h, stubVerifier{}, appEnv)
	return r
}

func TestPostOAuth_InvalidProvider_Returns422(t *testing.T) {
	r := setupRouter("development")
	body := bytes.NewBufferString(`{"provider":"github","access_token":"x"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestPostOAuth_Success_Returns200WithTokenAndUserDTO(t *testing.T) {
	r := setupRouter("development")
	body := bytes.NewBufferString(`{"provider":"google_oauth2","id_token":"tok"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, true, resp["status"])
	require.Equal(t, float64(200), resp["code"])

	data := resp["data"].(map[string]any)
	require.Equal(t, "jwt-token", data["token"])

	user := data["user"].(map[string]any)
	for _, key := range []string{"id", "slug", "email", "name", "avatar_url", "about", "city", "role", "available_books_count", "created_at"} {
		_, exists := user[key]
		require.True(t, exists, "missing user key: %s", key)
	}
}

func TestPostDevLogin_NotMountedInProduction_Returns404(t *testing.T) {
	r := setupRouter("production")
	body := bytes.NewBufferString(`{"email":"dev@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/dev_login", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetProfile_Unauthenticated_Returns401(t *testing.T) {
	r := setupRouter("development")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/profile", nil)
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}
