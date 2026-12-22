package apperr_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/apperr"
)

func TestAppError_WrapAndAs(t *testing.T) {
	err := apperr.NotFound("user not found", pgx.ErrNoRows)

	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindNotFound, appErr.Kind)
	require.Equal(t, "user not found", appErr.Message)
	require.True(t, errors.Is(err, pgx.ErrNoRows))
}
