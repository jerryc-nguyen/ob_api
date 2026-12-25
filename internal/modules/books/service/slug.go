package service

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func GenerateProductKey(name, author string) string {
	cleanName := cleanInvisibleChars(name)
	cleanAuthor := cleanInvisibleChars(author)

	if cleanAuthor != "" {
		cleanName = stripAuthorPhrase(cleanName, cleanAuthor)
	}

	nameSlug := toBookSlug(cleanName)
	authorSlug := toBookSlug(cleanAuthor)
	if nameSlug == "" {
		nameSlug = "book"
	}
	if authorSlug == "" {
		authorSlug = "na"
	}

	return nameSlug + "-wr-by-" + authorSlug
}

func stripAuthorPhrase(name, author string) string {
	nameWords := strings.Fields(norm.NFC.String(name))
	authorWords := strings.Fields(norm.NFC.String(author))
	if len(authorWords) == 0 || len(nameWords) < len(authorWords) {
		return name
	}
	var out []string
	for i := 0; i < len(nameWords); {
		if i+len(authorWords) <= len(nameWords) && wordsEqualFold(nameWords[i:i+len(authorWords)], authorWords) {
			i += len(authorWords)
			continue
		}
		out = append(out, nameWords[i])
		i++
	}
	return strings.Join(out, " ")
}

func wordsEqualFold(a, b []string) bool {
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

func cleanInvisibleChars(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && !unicode.IsSpace(r)) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

func toBookSlug(s string) string {
	decomposed := norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	prevDash := false
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r == 'đ' {
			r = 'd'
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func randomSuffix4Hex() string {
	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	return hex.EncodeToString(suffix[:])
}
