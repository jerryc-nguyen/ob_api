package mediakit

import "strings"

// DefaultAvatars holds fallback avatar URLs configured in settings.yml for
// legacy OAuth providers whose external avatar links are broken or rate-limited.
type DefaultAvatars struct {
	FB string
	GG string
}

// AvatarPresenter normalizes user/conversation avatar URLs before returning them
// in API responses.
type AvatarPresenter struct {
	photoHost      string
	defaultAvatars DefaultAvatars
}

func NewAvatarPresenter(photoHost string, defaults DefaultAvatars) *AvatarPresenter {
	return &AvatarPresenter{
		photoHost: strings.TrimSpace(photoHost),
		defaultAvatars: DefaultAvatars{
			FB: strings.TrimSpace(defaults.FB),
			GG: strings.TrimSpace(defaults.GG),
		},
	}
}

// Present transforms raw avatar_url according to the following rules:
//  1. Empty/whitespace returns "".
//  2. URLs containing "googleusercontent" return default_avatars.gg (when configured).
//  3. URLs containing "facebook.com" return default_avatars.fb (when configured).
//  4. Relative paths are prefixed with photoHost via ResolveURL; other absolute URLs pass through.
func (p *AvatarPresenter) Present(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if p == nil {
		return trimmed
	}

	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "googleusercontent") && p.defaultAvatars.GG != "" {
		return p.defaultAvatars.GG
	}
	if strings.Contains(lower, "facebook.com") && p.defaultAvatars.FB != "" {
		return p.defaultAvatars.FB
	}

	return ResolveURL(p.photoHost, trimmed)
}
