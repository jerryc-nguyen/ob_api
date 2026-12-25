package bookmark_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/bookmark"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/internal/platform/middleware"
)

type stubTokenVerifier struct{}

func (stubTokenVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 8, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

type stubShelfToggler struct {
	res contracts.ShelfToggleResult
	err error
}

func (s stubShelfToggler) ToggleBook(ctx context.Context, shelfSlug string, bookID int64) (contracts.ShelfToggleResult, error) {
	if s.err != nil {
		return contracts.ShelfToggleResult{}, s.err
	}
	return s.res, nil
}

func TestBookmarkHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("requires auth", func(t *testing.T) {
		r := gin.New()
		svc := newTestService(newFakeUserBookStore(), &fakeTxMgr{}, stubShelfToggler{})
		h := bookmark.NewHandler(svc, logger.New("test"))
		r.POST("/api/v1/books/bookmark", middleware.RequireAuth(stubTokenVerifier{}), h.Toggle)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/books/bookmark", bytes.NewBufferString(`{"book_id":191924,"shelf_slug":"tieu-thuyet-viet-nam"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("toggles book on shelf", func(t *testing.T) {
		r := gin.New()
		store := newFakeUserBookStore()
		svc := newTestService(store, &fakeTxMgr{}, stubShelfToggler{res: contracts.ShelfToggleResult{Saved: true, BooksCount: 5}})
		h := bookmark.NewHandler(svc, logger.New("test"))
		r.POST("/api/v1/books/bookmark", middleware.RequireAuth(stubTokenVerifier{}), h.Toggle)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/books/bookmark", bytes.NewBufferString(`{"book_id":191924,"shelf_slug":"tieu-thuyet-viet-nam"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer good")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, true, body["status"])
		data := body["data"].(map[string]any)
		require.Equal(t, true, data["saved"])
		require.Equal(t, float64(5), data["books_count"])
		require.Len(t, store.created, 1)
	})
}
