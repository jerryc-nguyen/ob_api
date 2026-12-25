package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/book_parsers/service"
	"ob_v2/api/internal/modules/book_parsers/tiki"
)

type stubParser struct {
	supports bool
	out      tiki.ParsedBook
	err      error
}

func (s stubParser) Source() string { return "tiki" }
func (s stubParser) Supports(rawURL string) bool {
	return s.supports
}
func (s stubParser) ParseURL(ctx context.Context, rawURL string) (tiki.ParsedBook, error) {
	return s.out, s.err
}

func TestParseBookURL(t *testing.T) {
	t.Run("empty url returns validation error", func(t *testing.T) {
		svc := service.New(stubParser{supports: true})
		_, err := svc.ParseBookURL(context.Background(), "   ")
		require.Error(t, err)
	})

	t.Run("unsupported url returns validation error", func(t *testing.T) {
		svc := service.New(stubParser{supports: false})
		_, err := svc.ParseBookURL(context.Background(), "https://fahasa.com/book.html")
		require.Error(t, err)
	})

	t.Run("upstream error returns error", func(t *testing.T) {
		svc := service.New(stubParser{supports: true, err: errors.New("403")})
		_, err := svc.ParseBookURL(context.Background(), "https://tiki.vn/book-p123.html")
		require.Error(t, err)
	})

	t.Run("valid url returns parsed book", func(t *testing.T) {
		svc := service.New(stubParser{
			supports: true,
			out:      tiki.ParsedBook{SourceKey: "tiki_123", Name: "Test Book"},
		})
		got, err := svc.ParseBookURL(context.Background(), "https://tiki.vn/book-p123.html")
		require.NoError(t, err)
		require.Equal(t, "tiki_123", got.SourceKey)
		require.Equal(t, "Test Book", got.Name)
	})
}
