package devlog_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"ob_v2/api/pkg/devlog"
)

func TestDevLog_GinMiddleware_LogsGetAndPostWithRedactionAndRestoresBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var buf bytes.Buffer

	dl, closeFn := devlog.New(devlog.Config{
		Out:        &buf,
		RedactKeys: []string{"token", "password"},
		SkipPaths:  []string{"/up"},
		NoColor:    true,
	})
	defer closeFn()

	r := gin.New()
	r.Use(dl.GinMiddleware())
	r.GET("/up", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/api/v1/books", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/v1/auth/oauth", func(c *gin.Context) {
		var body struct {
			Provider string `json:"provider"`
			Token    string `json:"token"`
		}
		require.NoError(t, c.ShouldBindJSON(&body))
		require.Equal(t, "secret-tok", body.Token)
		c.Status(http.StatusOK)
	})

	// Skipped path
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/up", nil))
	require.Empty(t, buf.String())

	// GET with query params
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/books?page=1&filter=recent", nil))
	out := buf.String()
	require.Contains(t, out, `Started GET "/api/v1/books?page=1&filter=recent"`)
	require.Contains(t, out, `"page":"1"`)
	require.Contains(t, out, `Completed 200 OK`)

	buf.Reset()

	// POST with JSON body + secret redaction + body still readable by handler
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oauth", bytes.NewBufferString(`{"provider":"google","token":"secret-tok"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	out = buf.String()
	require.Contains(t, out, `Started POST "/api/v1/auth/oauth"`)
	require.Contains(t, out, `[FILTERED]`)
	require.NotContains(t, out, `secret-tok`)
	require.Contains(t, out, `Completed 200 OK`)
}

func TestDevLog_PgxTracer_LogsRailsStyleModelAndAction(t *testing.T) {
	var buf bytes.Buffer
	dl, closeFn := devlog.New(devlog.Config{
		Out:            &buf,
		SlowQueryLimit: 50 * time.Millisecond,
		NoColor:        true,
	})
	defer closeFn()

	tracer := dl.PgxTracer()

	// 1. SELECT -> Book Load (strips sqlc -- name comment)
	ctx := tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
		SQL:  "-- name: GetBookByID :one\nSELECT * FROM books WHERE id = $1",
		Args: []any{42},
	})
	tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	// 2. SELECT COUNT(*) -> Review Count
	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "-- name: CountReviews :one\nSELECT COUNT(*) FROM reviews WHERE deleted_at IS NULL",
		}),
		nil,
		pgx.TraceQueryEndData{},
	)

	// 3. INSERT -> UserBook Create
	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "INSERT INTO user_books (user_id, book_id) VALUES ($1, $2)",
		}),
		nil,
		pgx.TraceQueryEndData{},
	)

	// 4. UPDATE -> Collection Update
	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "UPDATE collections SET books_count = $1 WHERE id = $2",
		}),
		nil,
		pgx.TraceQueryEndData{},
	)

	// 5. DELETE + error -> Vote Destroy + err
	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "DELETE FROM votes WHERE id = $1",
		}),
		nil,
		pgx.TraceQueryEndData{Err: errors.New("syntax error")},
	)

	out := buf.String()
	require.Contains(t, out, "Book Load (")
	require.Contains(t, out, "SELECT * FROM books WHERE id = $1")
	require.NotContains(t, out, "-- name: GetBookByID")
	require.Contains(t, out, "args=[42]")
	require.Contains(t, out, "Review Count (")
	require.Contains(t, out, "UserBook Create (")
	require.Contains(t, out, "Collection Update (")
	require.Contains(t, out, "Vote Destroy (")
	require.Contains(t, out, "syntax error")
	require.Contains(t, out, "↳ ")
	require.Contains(t, out, "devlog_test.go:")
	require.Contains(t, out, ":in 'devlog_test.TestDevLog_PgxTracer_LogsRailsStyleModelAndAction'")
}

func TestDevLog_WritesToLogFile(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "log", "development.log")
	var buf bytes.Buffer
	dl, closeFn := devlog.New(devlog.Config{
		Out:         &buf,
		LogFilePath: tmpFile,
		NoColor:     true,
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(dl.GinMiddleware())
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping", nil))
	require.NoError(t, closeFn())

	data, err := os.ReadFile(tmpFile)
	require.NoError(t, err)
	require.Contains(t, string(data), `Started GET "/ping"`)
}

func TestDevLog_PgxTracer_ColorsInsertGreenAndUpdateOrange(t *testing.T) {
	var buf bytes.Buffer
	dl, closeFn := devlog.New(devlog.Config{
		Out:     &buf,
		NoColor: false,
	})
	defer func() { _ = closeFn() }()

	tracer := dl.PgxTracer()

	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "INSERT INTO user_tags (user_id, tag_id) VALUES ($1, $2)",
		}),
		nil,
		pgx.TraceQueryEndData{},
	)
	require.Contains(t, buf.String(), "\033[32m")

	buf.Reset()
	tracer.TraceQueryEnd(
		tracer.TraceQueryStart(context.Background(), nil, pgx.TraceQueryStartData{
			SQL: "UPDATE user_tags SET books_count = 1 WHERE id = $1",
		}),
		nil,
		pgx.TraceQueryEndData{},
	)
	require.Contains(t, buf.String(), "\033[38;5;208m")
}

func TestDevLog_GinMiddleware_LogsCallerIDWhenPresent(t *testing.T) {
	var buf bytes.Buffer
	dl, closeFn := devlog.New(devlog.Config{
		Out:     &buf,
		NoColor: true,
	})
	defer func() { _ = closeFn() }()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(dl.GinMiddleware())
	r.POST("/api/v1/my_books", func(c *gin.Context) { c.Status(http.StatusCreated) })

	req := httptest.NewRequest(http.MethodPost, "/api/v1/my_books", nil)
	req.Header.Set("X-Caller-Id", "AddToLibraryModal__submit-btn-94b")
	r.ServeHTTP(httptest.NewRecorder(), req)

	require.Contains(t, buf.String(), "Caller-ID: AddToLibraryModal__submit-btn-94b")
}
