package service

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func NormalizeSearchText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	r := strings.NewReplacer("đ", "d", "Đ", "D")
	replaced := r.Replace(raw)

	decomposed := norm.NFD.String(replaced)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, ch := range decomposed {
		if unicode.Is(unicode.Mn, ch) {
			continue
		}
		b.WriteRune(unicode.ToLower(ch))
	}

	fields := strings.Fields(b.String())
	return strings.Join(fields, " ")
}
