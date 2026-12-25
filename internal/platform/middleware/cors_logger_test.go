package middleware_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/middleware"
)

func TestCORS_AllowsXCallerIDHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.CORS([]string{"http://localhost:3000"}))
	r.OPTIONS("/api/v1/my_books", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/my_books", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusNoContent, w.Code)
	require.Contains(t, w.Header().Get("Access-Control-Allow-Headers"), "X-Caller-Id")
}

func TestSlogLogger_LogsCallerIDWhenPresent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("includes caller_id when X-Caller-Id header is sent", func(t *testing.T) {
		var buf bytes.Buffer
		log := slog.New(slog.NewJSONHandler(&buf, nil))

		r := gin.New()
		r.Use(middleware.SlogLogger(log))
		r.GET("/api/v1/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		req.Header.Set("X-Caller-Id", "AddToLibraryModal__submit-btn-94b")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Contains(t, buf.String(), `"caller_id":"AddToLibraryModal__submit-btn-94b"`)
	})

	t.Run("omits caller_id when header is absent", func(t *testing.T) {
		var buf bytes.Buffer
		log := slog.New(slog.NewJSONHandler(&buf, nil))

		r := gin.New()
		r.Use(middleware.SlogLogger(log))
		r.GET("/api/v1/test", func(c *gin.Context) { c.Status(http.StatusOK) })

		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, buf.String(), `"caller_id"`)
	})
}
