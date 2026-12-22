package httpkit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/httpkit"
)

func TestParsePagination(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name        string
		query       string
		wantPage    int
		wantPerPage int
		wantOffset  int
	}{
		{"defaults", "", 1, 20, 0},
		{"negative page clamped", "?page=-2&per_page=10", 1, 10, 0},
		{"per_page capped at 50", "?page=3&per_page=200", 3, 50, 100},
		{"invalid strings fallback", "?page=abc&per_page=xyz", 1, 20, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/test"+tc.query, nil)

			p := httpkit.ParsePagination(c)
			require.Equal(t, tc.wantPage, p.Page)
			require.Equal(t, tc.wantPerPage, p.PerPage)
			require.Equal(t, tc.wantOffset, p.Offset())
		})
	}
}
