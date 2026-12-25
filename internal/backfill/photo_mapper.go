package backfill

import (
	"fmt"
	"strings"
)

// MapAttachmentTarget maps legacy Shoppe::Attachment (attachable_type, type)
// to (photos.attachable_type, photos.role, ok). Excluded legacy types return ok=false.
func MapAttachmentTarget(attachableType, stiType string) (string, string, bool) {
	switch attachableType {
	case "Shoppe::Product":
		if stiType == "" {
			return "book", "photo", true
		}
	case "Post":
		switch stiType {
		case "CoverImage":
			return "review", "cover", true
		case "Photo":
			return "review", "photo", true
		}
	case "User":
		switch stiType {
		case "Avatar":
			return "user", "avatar", true
		case "WallCoverImage":
			return "user", "wall_cover", true
		case "CoverImage":
			return "user", "cover", true
		}
	}
	return "", "", false
}

// BuildAttachmentPaths builds relative CarrierWave storage paths for original
// and thumb variants without embedding the CDN host prefix.
func BuildAttachmentPaths(targetType, role string, id int64, file string) (string, string) {
	clean := strings.TrimSpace(file)
	if clean == "" {
		return "", ""
	}
	dir := "uploads/attachments"
	if targetType == "user" && role == "avatar" {
		dir = "uploads/avatars"
	}
	return fmt.Sprintf("%s/%d/%s", dir, id, clean),
		fmt.Sprintf("%s/%d/thumb_%s", dir, id, clean)
}
