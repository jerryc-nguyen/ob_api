package books_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/books"
	"ob_v2/api/internal/modules/books/store/gen"
)

type spyBookQuerier struct {
	gen.Querier
	byIDCalls   int
	bySlugCalls int
	byKeyCalls  int
}

func (s *spyBookQuerier) GetBookByID(ctx context.Context, id int64) (gen.Book, error) {
	s.byIDCalls++
	if id == 191924 {
		return gen.Book{ID: 191924, Slug: "qua-tang-dieu-ky", Name: "Quà Tặng Diệu Kỳ"}, nil
	}
	return gen.Book{}, pgx.ErrNoRows
}

func (s *spyBookQuerier) GetBookBySlug(ctx context.Context, slug string) (gen.Book, error) {
	s.bySlugCalls++
	return gen.Book{}, pgx.ErrNoRows
}

func (s *spyBookQuerier) GetBookByProductKey(ctx context.Context, key string) (gen.Book, error) {
	s.byKeyCalls++
	return gen.Book{}, pgx.ErrNoRows
}

func TestPublicBookReader_GetBySlugOrID_NumericChecksIDFirst(t *testing.T) {
	q := &spyBookQuerier{}
	reader := books.NewPublicBookReader(q)

	got, err := reader.GetBySlugOrID(context.Background(), "191924")
	require.NoError(t, err)
	require.Equal(t, int64(191924), got.ID)
	require.Equal(t, 1, q.byIDCalls)
	require.Equal(t, 0, q.bySlugCalls)
	require.Equal(t, 0, q.byKeyCalls)
}
