package contentdoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// ParsedDoc holds the validated plain text, referenced upload IDs, and content presence flag
// extracted from a canonical ProseMirror/Tiptap content_json document.
type ParsedDoc struct {
	PlainText  string
	UploadIDs  []int64
	HasContent bool
}

type node struct {
	Type    string          `json:"type"`
	Attrs   json.RawMessage `json:"attrs,omitempty"`
	Content []node          `json:"content,omitempty"`
	Marks   []mark          `json:"marks,omitempty"`
	Text    string          `json:"text,omitempty"`
}

type mark struct {
	Type  string          `json:"type"`
	Attrs json.RawMessage `json:"attrs,omitempty"`
}

type headingAttrs struct {
	Level int `json:"level"`
}

type orderedListAttrs struct {
	Start *int    `json:"start,omitempty"`
	Type  *string `json:"type,omitempty"`
}

type imageAttrs struct {
	Src      string   `json:"src"`
	Alt      string   `json:"alt,omitempty"`
	Caption  string   `json:"caption,omitempty"`
	Width    *float64 `json:"width,omitempty"`
	Height   *float64 `json:"height,omitempty"`
	UploadID *int64   `json:"uploadId,omitempty"`
}

type linkAttrs struct {
	Href   string  `json:"href"`
	Target *string `json:"target,omitempty"`
	Rel    *string `json:"rel,omitempty"`
	Class  *string `json:"class,omitempty"`
	Title  *string `json:"title,omitempty"`
}

type parseState struct {
	uploadIDs            []int64
	seenUploadIDs        map[int64]struct{}
	hasImage             bool
	hasNonWhitespaceText bool
}

func (s *parseState) addUploadID(id int64) {
	if id <= 0 {
		return
	}
	if _, exists := s.seenUploadIDs[id]; exists {
		return
	}
	s.seenUploadIDs[id] = struct{}{}
	s.uploadIDs = append(s.uploadIDs, id)
}

// ValidateAndParse validates a canonical Medium-style ProseMirror/Tiptap JSON document
// against the allowed node/mark whitelist and extracts plain text and upload IDs.
func ValidateAndParse(raw json.RawMessage) (ParsedDoc, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ParsedDoc{}, errors.New("content_json must be a non-null JSON object")
	}

	var root node
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&root); err != nil {
		return ParsedDoc{}, fmt.Errorf("invalid content_json: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return ParsedDoc{}, errors.New("invalid content_json: trailing data")
	}

	if root.Type != "doc" {
		return ParsedDoc{}, fmt.Errorf("root node type must be doc, got %q", root.Type)
	}

	state := &parseState{
		seenUploadIDs: make(map[int64]struct{}),
	}

	plainText, err := validateBlockNode(root, true, state)
	if err != nil {
		return ParsedDoc{}, err
	}

	return ParsedDoc{
		PlainText:  plainText,
		UploadIDs:  state.uploadIDs,
		HasContent: state.hasNonWhitespaceText || state.hasImage,
	}, nil
}

func validateBlockNode(n node, isRoot bool, state *parseState) (string, error) {
	if len(n.Marks) > 0 {
		return "", fmt.Errorf("node type %q cannot have marks", n.Type)
	}
	if n.Text != "" {
		return "", fmt.Errorf("node type %q cannot have text", n.Type)
	}

	switch n.Type {
	case "doc":
		if !isRoot {
			return "", errors.New("doc node can only appear at root")
		}
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		return joinChildBlocks(n.Content, "\n\n", state)

	case "paragraph":
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		return extractInlineText(n.Content, state)

	case "heading":
		var attrs headingAttrs
		if err := decodeStrictAttrs(n.Type, n.Attrs, &attrs); err != nil {
			return "", err
		}
		if attrs.Level != 2 && attrs.Level != 3 {
			return "", fmt.Errorf("heading level must be 2 or 3, got %d", attrs.Level)
		}
		return extractInlineText(n.Content, state)

	case "blockquote":
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		return joinChildBlocks(n.Content, "\n\n", state)

	case "bulletList":
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		return validateListChildren(n.Content, state)

	case "orderedList":
		if !isEmptyAttrs(n.Attrs) {
			var attrs orderedListAttrs
			if err := decodeStrictAttrs(n.Type, n.Attrs, &attrs); err != nil {
				return "", err
			}
			if attrs.Start != nil && *attrs.Start < 1 {
				return "", fmt.Errorf("orderedList start must be >= 1, got %d", *attrs.Start)
			}
		}
		return validateListChildren(n.Content, state)

	case "listItem":
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		return joinChildBlocks(n.Content, "\n", state)

	case "horizontalRule":
		if err := ensureNoAttrs(n.Type, n.Attrs); err != nil {
			return "", err
		}
		if len(n.Content) > 0 {
			return "", errors.New("horizontalRule cannot have content")
		}
		return "", nil

	case "image":
		if len(n.Content) > 0 {
			return "", errors.New("image node cannot have content")
		}
		var attrs imageAttrs
		if err := decodeStrictAttrs(n.Type, n.Attrs, &attrs); err != nil {
			return "", err
		}
		if err := validateHTTPURL("image src", attrs.Src); err != nil {
			return "", err
		}
		if attrs.Width != nil && *attrs.Width < 0 {
			return "", errors.New("image width must be non-negative")
		}
		if attrs.Height != nil && *attrs.Height < 0 {
			return "", errors.New("image height must be non-negative")
		}
		if attrs.UploadID != nil {
			if *attrs.UploadID < 0 {
				return "", errors.New("image uploadId must be non-negative")
			}
			state.addUploadID(*attrs.UploadID)
		}
		state.hasImage = true
		caption := strings.TrimSpace(attrs.Caption)
		if caption != "" {
			state.hasNonWhitespaceText = true
		}
		return caption, nil

	default:
		return "", fmt.Errorf("unsupported node type %q", n.Type)
	}
}

func validateListChildren(children []node, state *parseState) (string, error) {
	parts := make([]string, 0, len(children))
	for _, child := range children {
		if child.Type != "listItem" {
			return "", fmt.Errorf("list node must contain listItem children, got %q", child.Type)
		}
		text, err := validateBlockNode(child, false, state)
		if err != nil {
			return "", err
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n"), nil
}

func joinChildBlocks(children []node, sep string, state *parseState) (string, error) {
	parts := make([]string, 0, len(children))
	for _, child := range children {
		text, err := validateBlockNode(child, false, state)
		if err != nil {
			return "", err
		}
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, sep), nil
}

func extractInlineText(children []node, state *parseState) (string, error) {
	var b strings.Builder
	for _, child := range children {
		switch child.Type {
		case "text":
			if len(child.Content) > 0 {
				return "", errors.New("text node cannot have content")
			}
			if err := ensureNoAttrs(child.Type, child.Attrs); err != nil {
				return "", err
			}
			for _, m := range child.Marks {
				if err := validateMark(m); err != nil {
					return "", err
				}
			}
			if strings.TrimSpace(child.Text) != "" {
				state.hasNonWhitespaceText = true
			}
			b.WriteString(child.Text)
		case "hardBreak":
			if len(child.Content) > 0 || len(child.Marks) > 0 || child.Text != "" {
				return "", errors.New("hardBreak node cannot have content, marks, or text")
			}
			if err := ensureNoAttrs(child.Type, child.Attrs); err != nil {
				return "", err
			}
			b.WriteByte('\n')
		default:
			return "", fmt.Errorf("unsupported inline node type %q", child.Type)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

func validateMark(m mark) error {
	switch m.Type {
	case "bold", "italic":
		return ensureNoAttrs("mark "+m.Type, m.Attrs)
	case "link":
		var attrs linkAttrs
		// Tiptap Link mark emits target/rel/class alongside href; validate href strictly.
		if err := decodeStrictAttrs("link mark", m.Attrs, &attrs); err != nil {
			return err
		}
		return validateHTTPURL("link href", attrs.Href)
	default:
		return fmt.Errorf("unsupported mark type %q", m.Type)
	}
}

func validateHTTPURL(field, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%s is required", field)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", field, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must use http or https scheme with host", field)
	}
	return nil
}

func isEmptyAttrs(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}"))
}

func ensureNoAttrs(name string, raw json.RawMessage) error {
	if isEmptyAttrs(raw) {
		return nil
	}
	return fmt.Errorf("%s does not allow attrs", name)
}

func decodeStrictAttrs(name string, raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return fmt.Errorf("%s requires attrs", name)
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid %s attrs: %w", name, err)
	}
	return nil
}
