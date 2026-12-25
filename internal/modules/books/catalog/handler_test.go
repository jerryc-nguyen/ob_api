package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/books/catalog"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/internal/platform/sanitizer"
)

type stubCatalogSvc struct{}

func (stubCatalogSvc) ListBooks(ctx context.Context, filter string, p httpkit.Pagination) ([]presenter.BookItem, httpkit.PaginationMeta, error) {
	return []presenter.BookItem{}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0}, nil
}

func (stubCatalogSvc) GetBookDetail(ctx context.Context, slugOrKey string) (presenter.BookItem, error) {
	return presenter.BookItem{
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

func setupCatalogRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := catalog.NewHandler(stubCatalogSvc{}, sanitizer.New(), logger.New("test"))
	r.GET("/api/v1/books", h.List)
	r.GET("/api/v1/books/:slug", h.Detail)
	return r
}

func TestListBooks_InvalidFilter_Returns422(t *testing.T) {
	r := setupCatalogRouter()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/books?filter=unknown", nil))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestGetBookDetail_SanitizesDescriptionAndHasEmptyCollections(t *testing.T) {
	r := setupCatalogRouter()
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
