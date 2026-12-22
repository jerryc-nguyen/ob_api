//go:build integration

package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertest"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/app"
	"ob_v2/api/internal/config"
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/logger"
)

func TestAPIRouter_HealthAndDevLoginProfileFlow(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	_, err = pool.Exec(ctx, "TRUNCATE TABLE search_documents, river_job, votes, comments, reviews, collection_books, collections, user_books, book_attachments, books, oauth_accounts, users RESTART IDENTITY CASCADE")
	require.NoError(t, err)

	cfg := config.Config{
		AppEnv:         "test",
		DatabaseURL:    dbURL,
		JWTSecret:      "integration-test-secret",
		JWTTTL:         24 * time.Hour,
		AllowedOrigins: []string{"http://localhost:3000"},
		GoogleClientID: "test-google-client-id",
	}

	router, err := app.NewRouter(cfg, pool, logger.New("test"))
	require.NoError(t, err)

	// /up
	wUp := httptest.NewRecorder()
	router.ServeHTTP(wUp, httptest.NewRequest(http.MethodGet, "/up", nil))
	require.Equal(t, http.StatusOK, wUp.Code)

	// /readyz
	wReady := httptest.NewRecorder()
	router.ServeHTTP(wReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	require.Equal(t, http.StatusOK, wReady.Code)

	// POST /api/v1/auth/dev_login
	wLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/dev_login", bytes.NewBufferString(`{"email":"e2e@example.com","name":"E2E Reader"}`))
	reqLogin.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(wLogin, reqLogin)
	require.Equal(t, http.StatusOK, wLogin.Code)

	var loginResp struct {
		Status bool `json:"status"`
		Data   struct {
			Token string `json:"token"`
			User  struct {
				Email string `json:"email"`
			} `json:"user"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginResp))
	require.True(t, loginResp.Status)
	require.NotEmpty(t, loginResp.Data.Token)
	require.Equal(t, "e2e@example.com", loginResp.Data.User.Email)

	// GET /api/v1/auth/profile with Bearer token
	wProf := httptest.NewRecorder()
	reqProf := httptest.NewRequest(http.MethodGet, "/api/v1/auth/profile", nil)
	reqProf.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	router.ServeHTTP(wProf, reqProf)
	require.Equal(t, http.StatusOK, wProf.Code)

	// POST /api/v1/my_books -> GET /api/v1/books/:slug -> DELETE /api/v1/my_books/:id
	wCreate := httptest.NewRecorder()
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/my_books", bytes.NewBufferString(`{"name":"Go In Action","author":"William Kennedy"}`))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	router.ServeHTTP(wCreate, reqCreate)
	require.Equal(t, http.StatusCreated, wCreate.Code)

	var bookResp struct {
		Status bool `json:"status"`
		Data   struct {
			ID         int64  `json:"id"`
			ProductKey string `json:"product_key"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &bookResp))
	require.True(t, bookResp.Status)
	require.Positive(t, bookResp.Data.ID)

	wDetail := httptest.NewRecorder()
	router.ServeHTTP(wDetail, httptest.NewRequest(http.MethodGet, "/api/v1/books/"+bookResp.Data.ProductKey, nil))
	require.Equal(t, http.StatusOK, wDetail.Code)

	// POST /api/v1/collections -> POST /api/v1/collections/:slug/toggle_book
	wCol := httptest.NewRecorder()
	reqCol := httptest.NewRequest(http.MethodPost, "/api/v1/collections", bytes.NewBufferString(`{"name":"Go Shelf"}`))
	reqCol.Header.Set("Content-Type", "application/json")
	reqCol.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	router.ServeHTTP(wCol, reqCol)
	require.Equal(t, http.StatusCreated, wCol.Code)

	var colResp struct {
		Data struct {
			Slug string `json:"slug"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wCol.Body.Bytes(), &colResp))

	wToggle := httptest.NewRecorder()
	reqToggle := httptest.NewRequest(http.MethodPost, "/api/v1/collections/"+colResp.Data.Slug+"/toggle_book", bytes.NewBufferString(`{"book_id":1}`))
	reqToggle.Header.Set("Content-Type", "application/json")
	reqToggle.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	router.ServeHTTP(wToggle, reqToggle)
	require.Equal(t, http.StatusOK, wToggle.Code)

	// POST /api/v1/reviews -> enqueues ReviewRatingChangedArgs in river_job
	wRev := httptest.NewRecorder()
	reqRev := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(`{"book_id":1,"title":"Great","content":"Awesome Go book","vote_star":5}`))
	reqRev.Header.Set("Content-Type", "application/json")
	reqRev.Header.Set("Authorization", "Bearer "+loginResp.Data.Token)
	router.ServeHTTP(wRev, reqRev)
	require.Equal(t, http.StatusCreated, wRev.Code)

	rivertest.RequireInserted(ctx, t, riverpgxv5.New(pool), &contracts.ReviewRatingChangedArgs{BookID: 1}, nil)
	rivertest.RequireManyInserted(ctx, t, riverpgxv5.New(pool), []rivertest.ExpectedJob{
		{
			Args: &contracts.SearchDocUpsertArgs{
				EntityType:      "book",
				EntityID:        1,
				Slug:            bookResp.Data.ProductKey,
				Title:           "Go In Action",
				Subtitle:        "William Kennedy",
				PopularityScore: 0,
			},
		},
		{
			Args: &contracts.SearchDocUpsertArgs{
				EntityType:      "collection",
				EntityID:        1,
				Slug:            colResp.Data.Slug,
				Title:           "Go Shelf",
				PopularityScore: 1,
			},
		},
	})

	// GET /api/v1/search/books & /autocomplete
	wSearch := httptest.NewRecorder()
	router.ServeHTTP(wSearch, httptest.NewRequest(http.MethodGet, "/api/v1/search/books?q=go", nil))
	require.Equal(t, http.StatusOK, wSearch.Code)

	wAC := httptest.NewRecorder()
	router.ServeHTTP(wAC, httptest.NewRequest(http.MethodGet, "/api/v1/search/autocomplete?q=go", nil))
	require.Equal(t, http.StatusOK, wAC.Code)
}
