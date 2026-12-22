package service

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"unicode"
)

func generateUserSlug(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}

	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "reader"
	}

	var suffix [3]byte
	_, _ = rand.Read(suffix[:])
	return base + "-" + hex.EncodeToString(suffix[:])
}
