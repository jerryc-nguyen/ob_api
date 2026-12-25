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
	"ob_v2/api/internal/modules/comments/handler"
	"ob_v2/api/internal/modules/comments/service"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
)

type stubCommentSvc struct{}

func (stubCommentSvc) ListComments(ctx context.Context, input service.ListCommentsInput) (service.ListCommentsResult, error) {
	now := time.Unix(1700000000, 0).UTC()
	return service.ListCommentsResult{
		Items: []service.CommentThreadHydrated{
			{
				CommentHydrated: service.CommentHydrated{
					Comment: gen.Comment{
						ID:              10,
						CommentableType: input.CommentableType,
						CommentableID:   input.CommentableID,
						UserID:          1,
						Comment:         "Hay quá!",
						CachedVotesUp:   3,
						CreatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
						UpdatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
					},
					User: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice", AvatarURL: "uploads/avatars/10/a.png"},
					Mentions: []contracts.UserSummary{
						{ID: 2, Name: "Bob", Slug: "bob", AvatarURL: "uploads/avatars/20/b.png"},
					},
					VotedByMe: true,
				},
				Replies: []service.CommentHydrated{},
			},
		},
		Meta:          httpkit.PaginationMeta{CurrentPage: 1, TotalPages: 1, TotalCount: 1},
		TotalComments: 1,
	}, nil
}

func (stubCommentSvc) SearchMentions(ctx context.Context, input service.SearchMentionsInput) ([]contracts.UserSummary, error) {
	return []contracts.UserSummary{
		{ID: 1, Name: "Alice", Slug: "alice", AvatarURL: "uploads/avatars/10/a.png"},
	}, nil
}

func (stubCommentSvc) CreateComment(ctx context.Context, input service.CreateCommentInput) (service.CommentHydrated, error) {
	now := time.Unix(1700000000, 0).UTC()
	return service.CommentHydrated{
		Comment: gen.Comment{
			ID:              11,
			CommentableType: input.CommentableType,
			CommentableID:   input.CommentableID,
			UserID:          1,
			ParentID:        input.ParentID,
			Comment:         input.Comment,
			CreatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
		},
		User: &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
	}, nil
}

func (stubCommentSvc) UpdateComment(ctx context.Context, commentID int64, body string) (service.CommentHydrated, error) {
	now := time.Unix(1700000000, 0).UTC()
	return service.CommentHydrated{
		Comment: gen.Comment{
			ID:              commentID,
			CommentableType: "Post",
			CommentableID:   42,
			UserID:          1,
			Comment:         body,
			CreatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:       pgtype.Timestamptz{Time: now.Add(time.Minute), Valid: true},
		},
		User:     &contracts.UserSummary{ID: 1, Name: "Alice", Slug: "alice"},
		IsEdited: true,
	}, nil
}

func (stubCommentSvc) DeleteComment(ctx context.Context, commentID int64) error { return nil }

type stubVerifier struct{}

func (stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "good" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := handler.NewCommentHandler(stubCommentSvc{}, logger.New("test"))
	h.SetPhotoHost("https://cdn.example.com")
	handler.RegisterRoutes(v1, h, stubVerifier{})
	return r
}

func TestListComments_PublicReturns200(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/comments?commentable_type=Post&commentable_id=42&sort=newest", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, true, body["status"])
	data := body["data"].(map[string]any)
	require.Equal(t, float64(1), data["total_comments"])
}

func TestUpdateComment_RequiresAuthAndReturns200(t *testing.T) {
	r := setupRouter()

	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPatch, "/api/v1/comments/10", bytes.NewBufferString(`{"comment":"Updated"}`))
	req1.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w1, req1)
	require.Equal(t, http.StatusUnauthorized, w1.Code)

	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPatch, "/api/v1/comments/10", bytes.NewBufferString(`{"comment":"Updated"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer good")
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)
}

func TestSearchMentions_Returns200(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/comments/mentions?q=ali&commentable_type=Post&commentable_id=42", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Status bool `json:"status"`
		Data   struct {
			Items []handler.CommentUserDTO `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, body.Status)
	require.Len(t, body.Data.Items, 1)
	require.Equal(t, "https://cdn.example.com/uploads/avatars/10/a.png", body.Data.Items[0].AvatarURL)
}

func TestListComments_ResolvesAvatarURLs(t *testing.T) {
	r := setupRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/comments?commentable_type=Post&commentable_id=42&sort=newest", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Data handler.CommentListResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Len(t, body.Data.Items, 1)
	require.NotNil(t, body.Data.Items[0].User)
	require.Equal(t, "https://cdn.example.com/uploads/avatars/10/a.png", body.Data.Items[0].User.AvatarURL)
	require.Len(t, body.Data.Items[0].Mentions, 1)
	require.Equal(t, "https://cdn.example.com/uploads/avatars/20/b.png", body.Data.Items[0].Mentions[0].AvatarURL)
}
