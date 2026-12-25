package mediakit_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/mediakit"
)

func TestAvatarPresenter_Present(t *testing.T) {
	const (
		host = "https://obook-assets.sgp1.cdn.digitaloceanspaces.com"
		fb   = "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/fb_avatar.png"
		gg   = "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/gg_avatar.png"
	)

	presenter := mediakit.NewAvatarPresenter(host, mediakit.DefaultAvatars{
		FB: fb,
		GG: gg,
	})

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "whitespace", raw: "   ", want: ""},
		{
			name: "googleusercontent replaced with gg default",
			raw:  "https://lh3.googleusercontent.com/a-/AOh14Gg4xAoteJFOFfIYu0ZP7EgVUubB1ioKjVftUr4mk4A=s96-c",
			want: gg,
		},
		{
			name: "googleusercontent case insensitive",
			raw:  "https://LH5.GoogleUserContent.com/-5m33ZcVd-PI/photo.jpg",
			want: gg,
		},
		{
			name: "facebook.com replaced with fb default",
			raw:  "http://graph.facebook.com/v2.10/162947609318655/picture",
			want: fb,
		},
		{
			name: "facebook.com https replaced with fb default",
			raw:  "https://graph.FACEBOOK.com/12345/picture?type=large",
			want: fb,
		},
		{
			name: "relative path resolved with photoHost",
			raw:  "uploads/avatars/8129/gg_avatar.png",
			want: host + "/uploads/avatars/8129/gg_avatar.png",
		},
		{
			name: "other https url preserved",
			raw:  "https://scontent.fdad2-1.fna.fbcdn.net/v/t1.0-1/photo.jpg",
			want: "https://scontent.fdad2-1.fna.fbcdn.net/v/t1.0-1/photo.jpg",
		},
		{
			name: "already resolved default avatar is idempotent",
			raw:  gg,
			want: gg,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, presenter.Present(tc.raw))
		})
	}

	t.Run("no defaults configured leaves oauth urls intact", func(t *testing.T) {
		noDefaults := mediakit.NewAvatarPresenter(host, mediakit.DefaultAvatars{})
		require.Equal(t, "https://lh3.googleusercontent.com/a/123", noDefaults.Present("https://lh3.googleusercontent.com/a/123"))
		require.Equal(t, "http://graph.facebook.com/123/picture", noDefaults.Present("http://graph.facebook.com/123/picture"))
	})

	t.Run("nil presenter is safe", func(t *testing.T) {
		var nilPresenter *mediakit.AvatarPresenter
		require.Equal(t, "uploads/avatars/1/a.png", nilPresenter.Present(" uploads/avatars/1/a.png "))
	})
}
