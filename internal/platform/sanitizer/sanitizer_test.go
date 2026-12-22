package sanitizer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/sanitizer"
)

func TestSanitizer_StripsScriptTags(t *testing.T) {
	s := sanitizer.New()

	cleaned := s.CleanUGC(`<script>alert(1)</script><p>ok</p>`)
	require.Equal(t, `<p>ok</p>`, cleaned)

	plain := s.StripAll(`<script>alert(1)</script><p>ok</p>`)
	require.Equal(t, `ok`, plain)
}
