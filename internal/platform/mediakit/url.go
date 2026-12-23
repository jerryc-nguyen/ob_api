package mediakit

import "strings"

// ResolveURL prefixes a relative storage path with photoHost while leaving empty
// or already-qualified http(s) URLs (such as OAuth avatars) untouched.
func ResolveURL(photoHost, path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	host := strings.TrimRight(strings.TrimSpace(photoHost), "/")
	if host == "" {
		return trimmed
	}
	return host + "/" + strings.TrimLeft(trimmed, "/")
}
