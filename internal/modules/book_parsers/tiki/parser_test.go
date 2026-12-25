package tiki_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/book_parsers/tiki"
)

func TestSupports(t *testing.T) {
	p := tiki.NewParser(nil)

	require.True(t, p.Supports("https://tiki.vn/sach-nguoi-thong-minh-hoc-tap-nhu-the-nao-tai-ban-2022-p197655113.html"))
	require.True(t, p.Supports("https://www.tiki.vn/sach-abc-p197655113.html?spid=197655115"))
	require.True(t, p.Supports("https://m.tiki.vn/sach-abc-p123.html"))

	require.False(t, p.Supports("https://tiki.vn/nha-sach-tiki/c8322"))
	require.False(t, p.Supports("https://fahasa.com/sach-abc-p123.html"))
	require.False(t, p.Supports("not-a-url"))
	require.False(t, p.Supports(""))
}

func TestParse_TikiFixture(t *testing.T) {
	fixturePath := filepath.Join("testdata", "tiki_product.html")
	htmlBytes, err := os.ReadFile(fixturePath)
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(htmlBytes)
	}))
	defer srv.Close()

	p := tiki.NewParser(srv.Client())
	got, err := p.ParseURL(context.Background(), srv.URL+"/sach-nguoi-thong-minh-hoc-tap-nhu-the-nao-tai-ban-2022-p197655113.html")
	require.NoError(t, err)

	require.Equal(t, "tiki_197655113", got.SourceKey)
	require.Equal(t, "Sách Người Thông Minh Học Tập Như Thế Nào (Tái bản 2022)", got.Name)
	require.Equal(t, "Peak Learning", got.Author)
	require.Equal(t, "Nhà Xuất Bản Lao Động", got.Publisher)
	require.Equal(t, "Alphabooks", got.Company)
	require.Equal(t, "Vũ Thạch - Mai Linh", got.Translator)
	require.NotNil(t, got.PageCount)
	require.Equal(t, int32(412), *got.PageCount)
	require.Equal(t, "13 x 20.5 cm", got.Size)
	require.Equal(t, "Bìa mềm", got.CoverType)
	require.NotNil(t, got.PublishedAt)
	require.Equal(t, time.Date(2022, 9, 1, 0, 0, 0, 0, time.UTC), got.PublishedAt.UTC())
	require.Nil(t, got.Isbn13)
	require.NotEmpty(t, got.ImageURLs)
	require.Equal(t, got.ImageURLs[0], got.CoverImageURL)
	require.Contains(t, got.Description, "phương pháp học tập")
}

func TestParse_ErrorCases(t *testing.T) {
	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer srv.Close()

		p := tiki.NewParser(srv.Client())
		_, err := p.ParseURL(context.Background(), srv.URL+"/sach-p123.html")
		require.Error(t, err)
	})

	t.Run("missing __NEXT_DATA__", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<html><body>No data</body></html>"))
		}))
		defer srv.Close()

		p := tiki.NewParser(srv.Client())
		_, err := p.ParseURL(context.Background(), srv.URL+"/sach-p123.html")
		require.Error(t, err)
	})

	t.Run("non-string specification value does not break parse", func(t *testing.T) {
		html := `<html><script id="__NEXT_DATA__" type="application/json">{"props":{"initialState":{"productv2":{"productData":{"response":{"data":{"id":123,"name":"Book","specifications":[{"attributes":[{"code":"rating","value":5},{"code":"number_of_page","value":"200"}]}]}}}}}}}</script></html>`
		got, err := tiki.ParseHTML([]byte(html))
		require.NoError(t, err)
		require.Equal(t, "tiki_123", got.SourceKey)
		require.NotNil(t, got.PageCount)
		require.Equal(t, int32(200), *got.PageCount)
	})
}
