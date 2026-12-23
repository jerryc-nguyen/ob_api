package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/handler"
	"ob_v2/api/internal/modules/search/service"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
)

type stubSearchSvc struct{}

func (s stubSearchSvc) SearchBooks(ctx context.Context, rawQuery string, p httpkit.Pagination) ([]contracts.BookSummary, httpkit.PaginationMeta, error) {
	return []contracts.BookSummary{{ID: 1, Name: "Clean Code", Slug: "clean-code", ProductKey: "clean-code"}}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 1, TotalCount: 1}, nil
}

func (s stubSearchSvc) Autocomplete(ctx context.Context, rawQuery string) (service.AutocompleteResult, error) {
	return service.AutocompleteResult{
		Books: []contracts.BookSummary{{ID: 1, Name: "Clean Code", Slug: "clean-code", ProductKey: "clean-code"}},
		Users: []contracts.UserSummary{{ID: 10, Name: "Nguyễn Nhân", Slug: "nguyen-nhan", Email: "secret@example.com", City: "HCM", AvailableBooksCount: 2}},
	}, nil
}

func TestSearchEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewSearchHandler(stubSearchSvc{}, logger.New("test"))
	handler.RegisterRoutes(v1, h)

	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/v1/search/books?q=clean", nil))
	require.Equal(t, http.StatusOK, w1.Code)

	var resp1 map[string]any
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &resp1))
	require.Equal(t, true, resp1["status"])

	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/api/v1/search/autocomplete?q=clean", nil))
	require.Equal(t, http.StatusOK, w2.Code)

	var resp2 map[string]any
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &resp2))
	data := resp2["data"].(map[string]any)
	require.Len(t, data["books"], 1)
	users := data["users"].([]any)
	require.Len(t, users, 1)
	user0 := users[0].(map[string]any)
	require.Equal(t, "Nguyễn Nhân", user0["name"])
	require.NotContains(t, user0, "email")
	require.NotContains(t, data, "collections")
}
