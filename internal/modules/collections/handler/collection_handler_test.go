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
	"ob_v2/api/internal/modules/collections/handler"
	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
)

type stubColSvc struct{}

func (s stubColSvc) ListCollections(ctx context.Context, userSlug string, p httpkit.Pagination) ([]service.CollectionWithOwner, httpkit.PaginationMeta, error) {
	return []service.CollectionWithOwner{}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0}, nil
}

func (s stubColSvc) CreateCollection(ctx context.Context, input service.CreateCollectionInput) (service.CollectionWithOwner, error) {
	return service.CollectionWithOwner{
		Collection: gen.Collection{
			ID:             1,
			Name:           input.Name,
			Slug:           "fav-abc",
			CollectionType: "collection",
			OwnerID:        1,
			CreatedAt:      pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
		Owner: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
	}, nil
}

func (s stubColSvc) CollectionDetail(ctx context.Context, slugOrID, userSlug string, p httpkit.Pagination) (service.CollectionDetailResult, error) {
	return service.CollectionDetailResult{
		Collection: service.CollectionWithOwner{
			Collection: gen.Collection{ID: 1, Name: "Fav", Slug: slugOrID, CollectionType: "collection"},
		},
		Items: []service.CollectionBookItem{},
		Meta:  httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0},
	}, nil
}

func (s stubColSvc) ToggleBook(ctx context.Context, slug string, bookID int64) (service.ToggleBookResult, error) {
	return service.ToggleBookResult{Added: true, BooksCount: 1}, nil
}

type stubVerifier struct{}

func (s stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewCollectionHandler(stubColSvc{}, logger.New("test"))
	handler.RegisterRoutes(v1, h, stubVerifier{})
	return r
}

func TestCreateCollection_RequiresAuth(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/collections", bytes.NewBufferString(`{"name":"Fav"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestCreateCollection_ValidatesName(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/collections", bytes.NewBufferString(`{"name":"A"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestCreateCollection_Returns201WithOwner(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/collections", bytes.NewBufferString(`{"name":"Favorites"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "Favorites", data["name"])
	owner := data["owner"].(map[string]any)
	require.Equal(t, "Alice", owner["name"])
}
