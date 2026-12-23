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
	"ob_v2/api/internal/modules/reviews/handler"
	"ob_v2/api/internal/modules/reviews/service"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
	"ob_v2/api/internal/platform/sanitizer"
)

type stubReviewSvc struct{}

func (s stubReviewSvc) Feeds(ctx context.Context, input service.FeedsInput) ([]service.ReviewHydrated, httpkit.PaginationMeta, error) {
	return []service.ReviewHydrated{}, httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 0, TotalCount: 0}, nil
}
func (s stubReviewSvc) GetReview(ctx context.Context, id int64) (service.ReviewHydrated, error) {
	if id == 99 {
		actor, ok := contracts.ActorFromContext(ctx)
		if !ok || actor.UserID != 1 {
			return service.ReviewHydrated{}, apperr.NotFound("Không tìm thấy review", nil)
		}
		return service.ReviewHydrated{
			Review: gen.Review{
				ID:         id,
				UserID:     1,
				BookID:     10,
				ProductKey: "clean-code",
				Title:      "Owner Draft",
				Status:     "draft",
				CreatedAt:  pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
				UpdatedAt:  pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			},
			User: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
			Book: &contracts.BookSummary{ID: 10, Name: "Clean Code", Slug: "clean-code", ProductKey: "clean-code"},
		}, nil
	}
	return service.ReviewHydrated{
		Review: gen.Review{
			ID:          id,
			UserID:      1,
			BookID:      10,
			ProductKey:  "clean-code",
			Title:       "Clean Code Review",
			Content:     "<p>Great book</p>",
			ContentHtml: "<p>Great book</p>",
			VoteStar:    5,
			CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
		User: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
		Book: &contracts.BookSummary{ID: 10, Name: "Clean Code", Slug: "clean-code", ProductKey: "clean-code"},
	}, nil
}
func (s stubReviewSvc) CreateReview(ctx context.Context, input service.CreateReviewInput) (service.ReviewHydrated, error) {
	return service.ReviewHydrated{
		Review: gen.Review{
			ID:          1,
			UserID:      1,
			BookID:      10,
			ProductKey:  "clean-code",
			Title:       input.Title,
			Content:     input.Content,
			ContentHtml: input.Content,
			VoteStar:    input.VoteStar,
			CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
		User: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
		Book: &contracts.BookSummary{ID: 10, Name: "Clean Code", Slug: "clean-code", ProductKey: "clean-code"},
	}, nil
}
func (s stubReviewSvc) UpdateReview(ctx context.Context, id int64, input service.UpdateReviewInput) (service.ReviewHydrated, error) {
	return service.ReviewHydrated{}, nil
}
func (s stubReviewSvc) DeleteReview(ctx context.Context, id int64) error { return nil }
func (s stubReviewSvc) ToggleVote(ctx context.Context, votableType string, votableID int64) (service.ToggleVoteResult, error) {
	return service.ToggleVoteResult{Voted: true, VotesCount: 1}, nil
}
func (s stubReviewSvc) GetMyReviewByBookSlug(ctx context.Context, bookSlug string) (*service.ReviewHydrated, error) {
	if bookSlug == "none" {
		return nil, nil
	}
	pubAt := time.Unix(1700000500, 0).UTC()
	return &service.ReviewHydrated{
		Review: gen.Review{
			ID:          7,
			UserID:      1,
			BookID:      10,
			ProductKey:  "clean-code",
			Title:       "My Draft",
			Content:     "Body",
			ContentHtml: "<p>Body</p>",
			ContentJson: []byte(`{"type":"doc","content":[]}`),
			Status:      "draft",
			PublishedAt: pgtype.Timestamptz{Time: pubAt, Valid: true},
			CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		},
	}, nil
}

type stubVerifier struct{}

func (s stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	if token == "other" {
		return contracts.Actor{UserID: 2, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewReviewHandler(stubReviewSvc{}, sanitizer.New(), logger.New("test"))
	handler.RegisterRoutes(v1, h, stubVerifier{})
	return r
}

func TestCreateReview_RequiresAuth(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(`{"book_slug":"clean-code","content":"ok"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestGetReview_Returns200(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reviews/42", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, true, body["status"])
	data := body["data"].(map[string]any)
	require.Equal(t, float64(42), data["id"])
	require.Equal(t, "Clean Code Review", data["title"])
}

func TestCreateReview_SanitizesHTMLAndReturns201(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(`{"book_slug":"clean-code","content":"<script>x</script><p>Good</p>","vote_star":5}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "<p>Good</p>", data["safe_content_html"])
	require.Equal(t, []any{}, data["comments"])
}

func TestMyReview_RequiresAuthAndReturnsReviewOrNull(t *testing.T) {
	r := setupRouter()

	// Unauthenticated -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/books/clean-code/my-review", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Authenticated, none -> 200 with data: null
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/books/none/my-review", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var respNull map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &respNull))
	require.Equal(t, true, respNull["status"])
	require.Nil(t, respNull["data"])

	// Authenticated, existing -> 200 with ReviewDTO including status, published_at, content_json
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/books/clean-code/my-review", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	require.Equal(t, "draft", data["status"])
	require.NotNil(t, data["published_at"])
	require.NotNil(t, data["content_json"])
}

func TestCreateReview_DraftWithContentJSONOnlyReturns201(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(`{"book_slug":"clean-code","status":"draft","content_json":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Draft"}]}]}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code)
}

func TestGetReview_DraftVisibilityWithOptionalAuth(t *testing.T) {
	r := setupRouter()

	// Unauthenticated -> 404
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/reviews/99", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)

	// Non-owner -> 404
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/reviews/99", nil)
	req.Header.Set("Authorization", "Bearer other")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)

	// Owner -> 200
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/reviews/99", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, true, resp["status"])
	data := resp["data"].(map[string]any)
	require.Equal(t, float64(99), data["id"])
	require.Equal(t, "draft", data["status"])
}
