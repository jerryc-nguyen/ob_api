package library_test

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
	"ob_v2/api/internal/modules/books/library"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/internal/platform/middleware"
	"ob_v2/api/internal/platform/sanitizer"
)

type stubLibrarySvc struct{}

func (stubLibrarySvc) ListUserBooks(ctx context.Context, userSlug string, p httpkit.Pagination) (library.UserBooksResult, error) {
	return library.UserBooksResult{
		User:  contracts.UserSummary{ID: 1, Name: "Alice", Slug: userSlug},
		Items: []presenter.BookItem{},
		Meta:  httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0},
	}, nil
}

func (stubLibrarySvc) AddMyBook(ctx context.Context, input library.AddMyBookInput) (presenter.BookItem, bool, error) {
	return presenter.BookItem{
		ID:                    10,
		BookID:                5,
		Name:                  input.Name,
		ProductKey:            "k-1",
		SourceKey:             input.SourceKey,
		ImageURLs:             input.ImageURLs,
		UserUploadedImageURLs: input.UserUploadedImageURLs,
		Publisher:             input.Publisher,
	}, true, nil
}

func (stubLibrarySvc) UpdateMyBook(ctx context.Context, id int64, input library.UpdateMyBookInput) (presenter.BookItem, error) {
	return presenter.BookItem{ID: id, BookID: 5, Name: "Updated"}, nil
}

func (stubLibrarySvc) DeleteMyBook(ctx context.Context, id int64) error {
	return nil
}

type stubTokenVerifier struct{}

func (stubTokenVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupLibraryRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := library.NewHandler(stubLibrarySvc{}, sanitizer.New(), logger.New("test"))
	v1.GET("/users/:slug/books", h.UserBooks)
	g := v1.Group("/my_books", middleware.RequireAuth(stubTokenVerifier{}))
	g.POST("", h.Add)
	g.PATCH("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
	return r
}

func TestMyBooks_RequiresAuth(t *testing.T) {
	r := setupLibraryRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/my_books", bytes.NewBufferString(`{"name":"X"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestMyBooks_AddAcceptsMetadataAndImages(t *testing.T) {
	r := setupLibraryRouter()
	w := httptest.NewRecorder()
	payload := `{"source_key":"tiki_197655113","name":"Test","image_urls":["https://cdn/1.jpg"],"user_uploaded_image_urls":["https://s3/u1.jpg"],"publisher":"NXB"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/my_books", bytes.NewBufferString(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "tiki_197655113", data["source_key"])
	require.Equal(t, "NXB", data["publisher"])
	require.Equal(t, []any{"https://cdn/1.jpg"}, data["image_urls"])
	require.Equal(t, []any{"https://s3/u1.jpg"}, data["user_uploaded_image_urls"])
}
