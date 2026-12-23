package contentdoc_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/reviews/contentdoc"
)

func TestValidateAndParse_ValidMediumDoc(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{
				"type": "heading",
				"attrs": {"level": 2},
				"content": [{"type": "text", "text": "Why this book matters"}]
			},
			{
				"type": "paragraph",
				"content": [
					{"type": "text", "text": "A "},
					{"type": "text", "marks": [{"type": "bold"}], "text": "bold"},
					{"type": "text", "text": " claim with "},
					{
						"type": "text",
						"marks": [{"type": "link", "attrs": {"href": "https://example.com/ref", "target": "_blank", "rel": "noopener noreferrer"}}],
						"text": "reference"
					},
					{"type": "hardBreak"},
					{"type": "text", "marks": [{"type": "italic"}], "text": "on a new line"}
				]
			},
			{
				"type": "blockquote",
				"content": [
					{"type": "paragraph", "content": [{"type": "text", "text": "Memorable quote"}]}
				]
			},
			{
				"type": "bulletList",
				"content": [
					{"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Point one"}]}]},
					{"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Point two"}]}]}
				]
			},
			{
				"type": "orderedList",
				"attrs": {"start": 1},
				"content": [
					{"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Step one"}]}]}
				]
			},
			{
				"type": "horizontalRule"
			},
			{
				"type": "image",
				"attrs": {
					"src": "https://cdn.example.com/ob/1/review_images/photo.jpg",
					"alt": "Book cover",
					"caption": "First edition cover",
					"width": 800,
					"height": 600,
					"uploadId": 12
				}
			},
			{
				"type": "image",
				"attrs": {
					"src": "https://cdn.example.com/ob/1/review_images/photo.jpg",
					"uploadId": 12
				}
			},
			{
				"type": "image",
				"attrs": {
					"src": "https://cdn.example.com/ob/1/review_images/photo2.jpg",
					"uploadId": 99
				}
			}
		]
	}`)

	parsed, err := contentdoc.ValidateAndParse(raw)
	require.NoError(t, err)
	require.True(t, parsed.HasContent)
	require.Equal(t, []int64{12, 99}, parsed.UploadIDs)
	require.Contains(t, parsed.PlainText, "Why this book matters")
	require.Contains(t, parsed.PlainText, "A bold claim with reference\non a new line")
	require.Contains(t, parsed.PlainText, "Memorable quote")
	require.Contains(t, parsed.PlainText, "Point one")
	require.Contains(t, parsed.PlainText, "Point two")
	require.Contains(t, parsed.PlainText, "Step one")
	require.Contains(t, parsed.PlainText, "First edition cover")
}

func TestValidateAndParse_RejectsUnknownNode(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "script", "content": [{"type": "text", "text": "alert(1)"}]}
		]
	}`)

	_, err := contentdoc.ValidateAndParse(raw)
	require.Error(t, err)
}

func TestValidateAndParse_RejectsUnknownMark(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{
				"type": "paragraph",
				"content": [
					{"type": "text", "marks": [{"type": "code"}], "text": "inline"}
				]
			}
		]
	}`)

	_, err := contentdoc.ValidateAndParse(raw)
	require.Error(t, err)
}

func TestValidateAndParse_RejectsUnsafeLinkProtocol(t *testing.T) {
	cases := []string{
		`javascript:alert(1)`,
		`data:text/html,<script>alert(1)</script>`,
		`ftp://example.com/file`,
		`//evil.com/path`,
		`https:opaque`,
		``,
	}

	for _, href := range cases {
		raw := json.RawMessage(`{
			"type": "doc",
			"content": [
				{
					"type": "paragraph",
					"content": [
						{"type": "text", "marks": [{"type": "link", "attrs": {"href": ` + mustJSON(t, href) + `}}], "text": "click"}
					]
				}
			]
		}`)

		_, err := contentdoc.ValidateAndParse(raw)
		require.Errorf(t, err, "expected error for href %q", href)
	}
}

func TestValidateAndParse_RejectsUnsafeImageSrc(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "image", "attrs": {"src": "javascript:alert(1)"}}
		]
	}`)

	_, err := contentdoc.ValidateAndParse(raw)
	require.Error(t, err)
}

func TestValidateAndParse_RejectsInvalidHeadingLevel(t *testing.T) {
	for _, level := range []int{0, 1, 4, 5} {
		raw := json.RawMessage(`{
			"type": "doc",
			"content": [
				{"type": "heading", "attrs": {"level": ` + jsonInt(level) + `}, "content": [{"type": "text", "text": "Title"}]}
			]
		}`)

		_, err := contentdoc.ValidateAndParse(raw)
		require.Errorf(t, err, "expected error for heading level %d", level)
	}

	// level 3 should succeed
	rawH3 := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "heading", "attrs": {"level": 3}, "content": [{"type": "text", "text": "Subheading"}]}
		]
	}`)
	parsed, err := contentdoc.ValidateAndParse(rawH3)
	require.NoError(t, err)
	require.True(t, parsed.HasContent)
	require.Equal(t, "Subheading", parsed.PlainText)
}

func TestValidateAndParse_EmptyDoc(t *testing.T) {
	raw := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)

	parsed, err := contentdoc.ValidateAndParse(raw)
	require.NoError(t, err)
	require.False(t, parsed.HasContent)
	require.Empty(t, parsed.PlainText)
	require.Empty(t, parsed.UploadIDs)
}

func TestValidateAndParse_ImageOnlyHasContent(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{"type": "image", "attrs": {"src": "https://cdn.example.com/a.jpg", "uploadId": 7}}
		]
	}`)

	parsed, err := contentdoc.ValidateAndParse(raw)
	require.NoError(t, err)
	require.True(t, parsed.HasContent)
	require.Equal(t, []int64{7}, parsed.UploadIDs)
	require.Empty(t, parsed.PlainText)
}

func TestValidateAndParse_RejectsNonDocRootAndInvalidJSON(t *testing.T) {
	_, err := contentdoc.ValidateAndParse(json.RawMessage(`{"type":"paragraph"}`))
	require.Error(t, err)

	_, err = contentdoc.ValidateAndParse(json.RawMessage(`null`))
	require.Error(t, err)

	_, err = contentdoc.ValidateAndParse(json.RawMessage(`{invalid`))
	require.Error(t, err)

	_, err = contentdoc.ValidateAndParse(nil)
	require.Error(t, err)
}

func TestValidateAndParse_AcceptsTiptapOrderedListTypeNullAndLinkTitleNull(t *testing.T) {
	raw := json.RawMessage(`{
		"type": "doc",
		"content": [
			{
				"type": "orderedList",
				"attrs": {"start": 1, "type": null},
				"content": [
					{
						"type": "listItem",
						"content": [
							{
								"type": "paragraph",
								"content": [
									{
										"type": "text",
										"text": "Tiptap link",
										"marks": [
											{
												"type": "link",
												"attrs": {
													"href": "https://example.com",
													"target": "_blank",
													"rel": "noopener noreferrer nofollow",
													"class": null,
													"title": null
												}
											}
										]
									}
								]
							}
						]
					}
				]
			}
		]
	}`)

	parsed, err := contentdoc.ValidateAndParse(raw)
	require.NoError(t, err)
	require.True(t, parsed.HasContent)
	require.Equal(t, "Tiptap link", parsed.PlainText)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func jsonInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
