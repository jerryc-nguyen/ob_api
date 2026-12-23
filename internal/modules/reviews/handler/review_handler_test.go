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
			PublishedAt: pgtype.Timestamptz{Time: time.Unix(1700000500, 0).UTC(), Valid: true},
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
func (s stubReviewSvc) GetMyBookReview(ctx context.Context, bookSlug string) (service.MyBookReviewResult, error) {
	if bookSlug == "none" {
		return service.MyBookReviewResult{}, nil
	}
	bookID := int64(10)
	revID := int64(7)
	pubAt := time.Unix(1700000500, 0).UTC()
	return service.MyBookReviewResult{
		Review: &service.ReviewHydrated{
			Review: gen.Review{
				ID:          revID,
				UserID:      1,
				BookID:      bookID,
				ProductKey:  "clean-code",
				Title:       "My Published Review",
				Content:     "Body",
				ContentHtml: "<p>Body</p>",
				ContentJson: []byte(`{"type":"doc","content":[]}`),
				VoteStar:    5,
				PublishedAt: pgtype.Timestamptz{Time: pubAt, Valid: true},
				CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
				UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			},
		},
		Draft: &gen.ArticleDraft{
			ID:          12,
			UserID:      1,
			Kind:        "review",
			BookID:      &bookID,
			ReviewID:    &revID,
			Title:       "My Draft",
			Content:     "Draft Body",
			ContentHtml: "<p>Draft Body</p>",
			ContentJson: []byte(`{"type":"doc","content":[]}`),
			VoteStar:    4,
			CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
			UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000100, 0).UTC(), Valid: true},
		},
	}, nil
}
func (s stubReviewSvc) UpsertReviewDraft(ctx context.Context, bookSlug string, input service.UpsertDraftInput) (gen.ArticleDraft, error) {
	bookID := int64(10)
	return gen.ArticleDraft{
		ID:          12,
		UserID:      1,
		Kind:        "review",
		BookID:      &bookID,
		ReviewID:    input.ReviewID,
		Title:       input.Title,
		Content:     input.Content,
		ContentHtml: input.Content,
		ContentJson: input.ContentJSON,
		VoteStar:    input.VoteStar,
		CreatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000000, 0).UTC(), Valid: true},
		UpdatedAt:   pgtype.Timestamptz{Time: time.Unix(1700000100, 0).UTC(), Valid: true},
	}, nil
}
func (s stubReviewSvc) DeleteDraft(ctx context.Context, draftID int64) error {
	if draftID == 999 {
		return apperr.NotFound("Không tìm thấy bản nháp", nil)
	}
	return nil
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

func TestMyReview_RequiresAuthAndReturnsMyBookReviewDTO(t *testing.T) {
	r := setupRouter()

	// Unauthenticated -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/books/clean-code/my-review", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Authenticated, none -> 200 with {review: null, draft: null}
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/books/none/my-review", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var respNull map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &respNull))
	require.Equal(t, true, respNull["status"])
	dataNull := respNull["data"].(map[string]any)
	require.Nil(t, dataNull["review"])
	require.Nil(t, dataNull["draft"])

	// Authenticated, existing -> 200 with MyBookReviewDTO{review, draft}
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/books/clean-code/my-review", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data := resp["data"].(map[string]any)
	rev := data["review"].(map[string]any)
	require.NotNil(t, rev["published_at"])
	require.NotNil(t, rev["content_json"])
	_, hasStatus := rev["status"]
	require.False(t, hasStatus)

	draft := data["draft"].(map[string]any)
	require.Equal(t, float64(12), draft["id"])
	require.Equal(t, "review", draft["kind"])
	require.Equal(t, "My Draft", draft["title"])
}

func TestUpsertDraft_RequiresAuthAndReturns200(t *testing.T) {
	r := setupRouter()

	// Unauthenticated -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/books/clean-code/draft", bytes.NewBufferString(`{"title":"Draft"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Authenticated -> 200
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/books/clean-code/draft", bytes.NewBufferString(`{"title":"Draft","content_json":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"WIP"}]}]}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Equal(t, true, resp["status"])
	data := resp["data"].(map[string]any)
	require.Equal(t, float64(12), data["id"])
	require.Equal(t, "Draft", data["title"])
}

func TestDeleteDraft_RequiresAuthAndReturns200(t *testing.T) {
	r := setupRouter()

	// Unauthenticated -> 401
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/drafts/12", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	// Authenticated -> 200
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/drafts/12", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	// Missing -> 404
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/drafts/999", nil)
	req.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}
