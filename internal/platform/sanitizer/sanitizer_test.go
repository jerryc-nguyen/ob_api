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

func TestCleanUGC_AllowsMediumEditorialTagsAndStripsXSS(t *testing.T) {
	s := sanitizer.New()

	input := `<h2>Heading 2</h2><h3>Heading 3</h3><p>Paragraph with <strong>bold</strong>, <em>italic</em>, <b>b</b>, <i>i</i>, and <a href="https://example.com" target="_blank" rel="noopener noreferrer">link</a><br></p><blockquote><p>Quote</p></blockquote><ul><li>Item 1</li></ul><ol><li>Item 2</li></ol><hr><figure><img src="https://cdn.example/a.jpg" alt="Cover" width="800" height="600" onerror="alert(1)"><figcaption>Cap</figcaption></figure><img src="javascript:alert(1)"><iframe src="https://evil.com"></iframe><script>alert(1)</script><a href="javascript:alert(1)">bad</a>`

	cleaned := s.CleanUGC(input)

	require.Contains(t, cleaned, `<h2>Heading 2</h2>`)
	require.Contains(t, cleaned, `<h3>Heading 3</h3>`)
	require.Contains(t, cleaned, `<hr>`)
	require.Contains(t, cleaned, `<figure>`)
	require.Contains(t, cleaned, `<figcaption>Cap</figcaption>`)
	require.Contains(t, cleaned, `src="https://cdn.example/a.jpg"`)
	require.Contains(t, cleaned, `alt="Cover"`)
	require.Contains(t, cleaned, `width="800"`)
	require.Contains(t, cleaned, `height="600"`)
	require.Contains(t, cleaned, `target="_blank"`)
	require.Contains(t, cleaned, `rel="`)
	require.Contains(t, cleaned, `noopener`)
	require.Contains(t, cleaned, `<blockquote>`)
	require.Contains(t, cleaned, `<ul><li>Item 1</li></ul>`)
	require.Contains(t, cleaned, `<ol><li>Item 2</li></ol>`)
	require.NotContains(t, cleaned, `<script>`)
	require.NotContains(t, cleaned, `<iframe`)
	require.NotContains(t, cleaned, `onerror`)
	require.NotContains(t, cleaned, `javascript:`)
}
