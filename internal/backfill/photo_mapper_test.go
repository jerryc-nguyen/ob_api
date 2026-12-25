package backfill_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/backfill"
)

func TestMapAttachmentTarget(t *testing.T) {
	tests := []struct {
		name           string
		attachableType string
		stiType        string
		wantType       string
		wantRole       string
		wantOK         bool
	}{
		{name: "product photo", attachableType: "Shoppe::Product", stiType: "", wantType: "book", wantRole: "photo", wantOK: true},
		{name: "review cover", attachableType: "Post", stiType: "CoverImage", wantType: "review", wantRole: "cover", wantOK: true},
		{name: "review photo", attachableType: "Post", stiType: "Photo", wantType: "review", wantRole: "photo", wantOK: true},
		{name: "user avatar", attachableType: "User", stiType: "Avatar", wantType: "user", wantRole: "avatar", wantOK: true},
		{name: "user wall cover", attachableType: "User", stiType: "WallCoverImage", wantType: "user", wantRole: "wall_cover", wantOK: true},
		{name: "user cover", attachableType: "User", stiType: "CoverImage", wantType: "user", wantRole: "cover", wantOK: true},
		{name: "excluded book detail", attachableType: "BookDetail", stiType: "", wantOK: false},
		{name: "excluded chat", attachableType: "Chat", stiType: "Photo", wantOK: false},
		{name: "excluded shop", attachableType: "Shop", stiType: "Avatar", wantOK: false},
		{name: "excluded sitemap", attachableType: "", stiType: "SitemapUpload", wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotRole, ok := backfill.MapAttachmentTarget(tc.attachableType, tc.stiType)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.wantType, gotType)
			require.Equal(t, tc.wantRole, gotRole)
		})
	}
}

func TestBuildAttachmentPaths(t *testing.T) {
	filePath, thumbPath := backfill.BuildAttachmentPaths("book", "photo", 217748, "cover.png")
	require.Equal(t, "uploads/attachments/217748/cover.png", filePath)
	require.Equal(t, "uploads/attachments/217748/thumb_cover.png", thumbPath)

	avatarPath, avatarThumb := backfill.BuildAttachmentPaths("user", "avatar", 8129, "gg_avatar.png")
	require.Equal(t, "uploads/avatars/8129/gg_avatar.png", avatarPath)
	require.Equal(t, "uploads/avatars/8129/thumb_gg_avatar.png", avatarThumb)

	emptyFile, emptyThumb := backfill.BuildAttachmentPaths("user", "avatar", 217748, "   ")
	require.Equal(t, "", emptyFile)
	require.Equal(t, "", emptyThumb)
}
