package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/book_parsers/handler"
	"ob_v2/api/internal/modules/book_parsers/tiki"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/sanitizer"
)

type stubVerifier struct{}

func (stubVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "valid" {
		return contracts.Actor{UserID: 1}, nil
	}
	return contracts.Actor{}, apperr.Unauthorized("invalid", nil)
}

type stubService struct {
	out tiki.ParsedBook
	err error
}

func (s stubService) ParseBookURL(ctx context.Context, rawURL string) (tiki.ParsedBook, error) {
	return s.out, s.err
}

func TestParseEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("requires auth", func(t *testing.T) {
		r := gin.New()
		h := handler.New(stubService{}, sanitizer.New(), slog.Default())
		handler.RegisterRoutes(r.Group("/api/v1"), h, stubVerifier{})

		req := httptest.NewRequest(http.MethodPost, "/api/v1/books/parse", bytes.NewBufferString(`{"url":"https://tiki.vn/a-p1.html"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("returns parsed book", func(t *testing.T) {
		r := gin.New()
		h := handler.New(stubService{
			out: tiki.ParsedBook{
				SourceKey: "tiki_197655113",
				Name:      "Test Book",
				ImageURLs: []string{"https://cdn/1.jpg"},
			},
		}, sanitizer.New(), slog.Default())
		handler.RegisterRoutes(r.Group("/api/v1"), h, stubVerifier{})

		req := httptest.NewRequest(http.MethodPost, "/api/v1/books/parse", bytes.NewBufferString(`{"url":"https://tiki.vn/a-p197655113.html"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer valid")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, true, body["status"])
		data := body["data"].(map[string]any)
		require.Equal(t, "tiki_197655113", data["source_key"])
		require.Equal(t, "Test Book", data["name"])
	})
}
