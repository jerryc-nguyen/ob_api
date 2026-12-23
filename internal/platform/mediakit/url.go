package mediakit

import (
	"strings"

	"ob_v2/api/internal/contracts"
)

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

// ToPhotoDTOs converts contract photos into API DTOs with resolved URLs.
func ToPhotoDTOs(photoHost string, photos []contracts.Photo) []contracts.PhotoDTO {
	out := make([]contracts.PhotoDTO, 0, len(photos))
	for _, p := range photos {
		out = append(out, contracts.PhotoDTO{
			ID:       p.ID,
			Role:     p.Role,
			URL:      ResolveURL(photoHost, p.FilePath),
			ThumbURL: ResolveURL(photoHost, p.ThumbPath),
			Width:    p.Width,
			Height:   p.Height,
			Nth:      p.Nth,
		})
	}
	return out
}

// SplitReviewPhotos extracts the resolved cover_image_url (role="cover") and
// non-cover gallery photos for a review.
func SplitReviewPhotos(photoHost string, photos []contracts.Photo) (string, []contracts.PhotoDTO) {
	var coverURL string
	gallery := make([]contracts.PhotoDTO, 0, len(photos))
	for _, p := range photos {
		if p.Role == "cover" && coverURL == "" {
			coverURL = ResolveURL(photoHost, p.FilePath)
			continue
		}
		gallery = append(gallery, contracts.PhotoDTO{
			ID:       p.ID,
			Role:     p.Role,
			URL:      ResolveURL(photoHost, p.FilePath),
			ThumbURL: ResolveURL(photoHost, p.ThumbPath),
			Width:    p.Width,
			Height:   p.Height,
			Nth:      p.Nth,
		})
	}
	return coverURL, gallery
}
