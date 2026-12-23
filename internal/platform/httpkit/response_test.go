package httpkit_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/logger"
)

func TestError_MapsKindsAndHidesInternal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := logger.New("test")

	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"not found", apperr.NotFound("Không tìm thấy", nil), http.StatusNotFound, "Không tìm thấy"},
		{"conflict", apperr.Conflict("Đã tồn tại", nil), http.StatusConflict, "Đã tồn tại"},
		{"validation", apperr.Validation("Dữ liệu không hợp lệ", nil), http.StatusUnprocessableEntity, "Dữ liệu không hợp lệ"},
		{"service unavailable", apperr.ServiceUnavailable("Chưa cấu hình", nil), http.StatusServiceUnavailable, "Chưa cấu hình"},
		{"unknown hides sql", errors.New("pq: relation secret_table does not exist"), http.StatusInternalServerError, "Đã có lỗi hệ thống, vui lòng thử lại sau"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)

			httpkit.Error(c, log, tc.err)

			require.Equal(t, tc.wantStatus, w.Code)
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, false, body["status"])
			require.Equal(t, float64(tc.wantStatus), body["code"])
			require.Nil(t, body["data"])
			require.Equal(t, tc.wantMessage, body["message"])
		})
	}
}
