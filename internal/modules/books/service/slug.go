package service

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"unicode"
)

var vietnameseCharMap = map[rune]rune{
	'à': 'a', 'á': 'a', 'ả': 'a', 'ã': 'a', 'ạ': 'a',
	'ă': 'a', 'ằ': 'a', 'ắ': 'a', 'ẳ': 'a', 'ẵ': 'a', 'ặ': 'a',
	'â': 'a', 'ầ': 'a', 'ấ': 'a', 'ẩ': 'a', 'ẫ': 'a', 'ậ': 'a',
	'đ': 'd',
	'è': 'e', 'é': 'e', 'ẻ': 'e', 'ẽ': 'e', 'ẹ': 'e',
	'ê': 'e', 'ề': 'e', 'ế': 'e', 'ể': 'e', 'ễ': 'e', 'ệ': 'e',
	'ì': 'i', 'í': 'i', 'ỉ': 'i', 'ĩ': 'i', 'ị': 'i',
	'ò': 'o', 'ó': 'o', 'ỏ': 'o', 'õ': 'o', 'ọ': 'o',
	'ô': 'o', 'ồ': 'o', 'ố': 'o', 'ổ': 'o', 'ỗ': 'o', 'ộ': 'o',
	'ơ': 'o', 'ờ': 'o', 'ớ': 'o', 'ở': 'o', 'ỡ': 'o', 'ợ': 'o',
	'ù': 'u', 'ú': 'u', 'ủ': 'u', 'ũ': 'u', 'ụ': 'u',
	'ư': 'u', 'ừ': 'u', 'ứ': 'u', 'ử': 'u', 'ữ': 'u', 'ự': 'u',
	'ỳ': 'y', 'ý': 'y', 'ỷ': 'y', 'ỹ': 'y', 'ỵ': 'y',
}

func GenerateProductKey(name, author string) string {
	cleanName := cleanInvisibleChars(name)
	cleanAuthor := cleanInvisibleChars(author)

	if cleanAuthor != "" {
		cleanName = stripAuthorCaseInsensitive(cleanName, cleanAuthor)
	}

	nameSlug := toBookSlug(cleanName)
	if nameSlug == "" {
		nameSlug = "book"
	}

	authorSlug := toBookSlug(cleanAuthor)
	if authorSlug == "" {
		authorSlug = "na"
	}

	return nameSlug + "-wr-by-" + authorSlug
}

func stripAuthorCaseInsensitive(name, author string) string {
	lowerName := strings.ToLower(name)
	lowerAuthor := strings.ToLower(author)
	idx := strings.Index(lowerName, lowerAuthor)
	if idx < 0 {
		return name
	}
	return strings.TrimSpace(name[:idx] + " " + name[idx+len(author):])
}

func cleanInvisibleChars(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

func toBookSlug(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if mapped, ok := vietnameseCharMap[r]; ok {
			r = mapped
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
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
