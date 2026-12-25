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
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/handler"
	"ob_v2/api/internal/modules/books/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/internal/platform/sanitizer"
)

type stubBooksSvc struct{}

func (s stubBooksSvc) ListBooks(ctx context.Context, filter string, p httpkit.Pagination) ([]service.BookItem, httpkit.PaginationMeta, error) {
	return []service.BookItem{}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0}, nil
}

func (s stubBooksSvc) GetBookDetail(ctx context.Context, slugOrKey string) (service.BookItem, error) {
	return service.BookItem{
		ID:          1,
		BookID:      1,
		Slug:        slugOrKey,
		ProductKey:  slugOrKey,
		Name:        "Clean Code",
		Description: `<script>alert(1)</script><p>Good book</p>`,
		OwnersCount: 3,
		CreatedAt:   time.Unix(1700000000, 0).UTC(),
	}, nil
}

func (s stubBooksSvc) ListUserBooks(ctx context.Context, userSlug string, p httpkit.Pagination) (service.UserBooksResult, error) {
	return service.UserBooksResult{
		User:  contracts.UserSummary{ID: 1, Name: "Alice", Slug: userSlug},
		Items: []service.BookItem{},
		Meta:  httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0},
	}, nil
}

func (s stubBooksSvc) AddMyBook(ctx context.Context, input service.AddMyBookInput) (service.BookItem, bool, error) {
	return service.BookItem{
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

func (s stubBooksSvc) UpdateMyBook(ctx context.Context, id int64, input service.UpdateMyBookInput) (service.BookItem, error) {
	return service.BookItem{ID: id, BookID: 5, Name: "Updated"}, nil
}

func (s stubBooksSvc) DeleteMyBook(ctx context.Context, id int64) error {
	return nil
}

type stubTokenVerifier struct{}

func (s stubTokenVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupBooksRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	bh := handler.NewBookHandler(stubBooksSvc{}, sanitizer.New(), logger.New("test"))
	mh := handler.NewMyBookHandler(stubBooksSvc{}, sanitizer.New(), logger.New("test"))
	handler.RegisterRoutes(v1, bh, mh, stubTokenVerifier{})
	return r
}

func TestListBooks_InvalidFilter_Returns422(t *testing.T) {
	r := setupBooksRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/books?filter=unknown", nil))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestGetBookDetail_SanitizesDescriptionAndHasEmptyCollections(t *testing.T) {
	r := setupBooksRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/books/clean-code", nil))
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "<p>Good book</p>", data["description"])
	require.Equal(t, []any{}, data["collections"])
	require.Equal(t, float64(0), data["reviews_count"])
}

func TestMyBooks_RequiresAuth(t *testing.T) {
	r := setupBooksRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/my_books", bytes.NewBufferString(`{"name":"X"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestMyBooks_AddAcceptsMetadataAndImages(t *testing.T) {
	r := setupBooksRouter()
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
