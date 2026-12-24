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

type stubColSvc struct {
	lastDetailActor contracts.Actor
	hasDetailActor  bool
	lastToggleInput service.ToggleBookInput
	lastCreateInput service.CreateCollectionInput
}

func (s *stubColSvc) ListCollections(ctx context.Context, userSlug, tagType string, p httpkit.Pagination) ([]service.CollectionWithOwner, httpkit.PaginationMeta, error) {
	return []service.CollectionWithOwner{}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0}, nil
}

func (s *stubColSvc) ListMyShelves(ctx context.Context, bookID *int64) ([]service.MyShelfItem, error) {
	return []service.MyShelfItem{
		{TagID: 1, Name: "Đã đọc", Slug: "da-doc", TagType: "shelf", IsDefault: true, Visibility: "public", CoverImageURL: "/covers/1.jpg", HasBook: true},
		{TagID: 2, Name: "Yêu thích", Slug: "yeu-thich", TagType: "shelf", IsDefault: true, Visibility: "public", HasBook: false},
	}, nil
}

func (s *stubColSvc) CreateCollection(ctx context.Context, input service.CreateCollectionInput) (service.CollectionWithOwner, error) {
	s.lastCreateInput = input
	vis := input.Visibility
	if vis == "" {
		vis = "public"
	}
	return service.CollectionWithOwner{
		Tag: gen.Tag{ID: 10, Name: input.Name, Slug: "favorites", TagType: "collection"},
		UserTag: gen.UserTag{
			ID:            1,
			UserID:        1,
			TagID:         10,
			Visibility:    vis,
			CoverImageUrl: "/covers/42.jpg",
			BooksCount:    1,
			CreatedAt:     pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
		Owner: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
	}, nil
}

func (s *stubColSvc) UpdateCollection(ctx context.Context, input service.UpdateCollectionInput) (service.CollectionWithOwner, error) {
	vis := "public"
	if input.Visibility != nil {
		vis = *input.Visibility
	}
	return service.CollectionWithOwner{
		Tag:     gen.Tag{ID: 10, Name: "Fav", Slug: input.Slug, TagType: "collection"},
		UserTag: gen.UserTag{ID: 1, UserID: 1, TagID: 10, Visibility: vis},
		Owner:   &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
	}, nil
}

func (s *stubColSvc) CollectionDetail(ctx context.Context, slug, userSlug string, p httpkit.Pagination) (service.CollectionDetailResult, error) {
	s.lastDetailActor, s.hasDetailActor = contracts.ActorFromContext(ctx)
	return service.CollectionDetailResult{
		Collection: service.CollectionWithOwner{
			Tag:     gen.Tag{ID: 1, Name: "Fav", Slug: slug, TagType: "collection"},
			UserTag: gen.UserTag{ID: 1, UserID: 1, TagID: 1, Visibility: "public"},
		},
		Items: []service.CollectionBookItem{},
		Meta:  httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0},
	}, nil
}

func (s *stubColSvc) ToggleBook(ctx context.Context, input service.ToggleBookInput) (service.ToggleBookResult, error) {
	s.lastToggleInput = input
	return service.ToggleBookResult{Added: true, BooksCount: 1, CoverImageURL: "/covers/42.jpg", UserTagID: 1}, nil
}

type stubVerifier struct{}

func (s stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupRouter(svc *stubColSvc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewCollectionHandler(svc, logger.New("test"))
	h.SetPhotoHost("https://cdn.example.com")
	handler.RegisterRoutes(v1, h, stubVerifier{})
	return r
}

func TestTagsRoutes_MyShelves(t *testing.T) {
	svc := &stubColSvc{}
	r := setupRouter(svc)

	// Requires auth
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tags/me?book_id=42", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Authenticated returns items with resolved cover_image_url
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/me?book_id=42", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	items := resp["data"].([]any)
	require.Len(t, items, 2)
	first := items[0].(map[string]any)
	require.Equal(t, "da-doc", first["slug"])
	require.Equal(t, true, first["has_book"])
	require.Equal(t, "https://cdn.example.com/covers/1.jpg", first["cover_image_url"])
}

func TestCreateTag_ValidatesAndPassesVisibilityAndBookID(t *testing.T) {
	svc := &stubColSvc{}
	r := setupRouter(svc)

	// Validation error on short name
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"A"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)

	// Valid create with visibility + book_id
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"Favorites","visibility":"private","book_id":42}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
	require.Equal(t, "private", svc.lastCreateInput.Visibility)
	require.NotNil(t, svc.lastCreateInput.BookID)
	require.Equal(t, int64(42), *svc.lastCreateInput.BookID)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "Favorites", data["name"])
	require.Equal(t, "private", data["visibility"])
	require.Equal(t, "https://cdn.example.com/covers/42.jpg", data["cover_image_url"])
}

func TestToggleTag_ResolvesCoverURL(t *testing.T) {
	svc := &stubColSvc{}
	r := setupRouter(svc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tags/da-doc/toggle", bytes.NewBufferString(`{"taggable_type":"book","taggable_id":42}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "da-doc", svc.lastToggleInput.Slug)
	require.Equal(t, int64(42), svc.lastToggleInput.TaggableID)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, true, data["added"])
	require.Equal(t, "https://cdn.example.com/covers/42.jpg", data["cover_image_url"])
}

func TestUpdateAndDetailTag_OptionalAuth(t *testing.T) {
	svc := &stubColSvc{}
	r := setupRouter(svc)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/tags/favorites", bytes.NewBufferString(`{"visibility":"private"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tags/favorites?user_slug=alice", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.True(t, svc.hasDetailActor)
	require.Equal(t, int64(1), svc.lastDetailActor.UserID)
}
