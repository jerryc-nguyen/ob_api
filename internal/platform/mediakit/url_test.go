package mediakit_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/platform/mediakit"
)

func TestResolveURL(t *testing.T) {
	const host = "https://obook-assets.sgp1.cdn.digitaloceanspaces.com"

	tests := []struct {
		name      string
		photoHost string
		path      string
		want      string
	}{
		{name: "both empty", photoHost: "", path: "", want: ""},
		{name: "empty path", photoHost: host, path: "", want: ""},
		{name: "whitespace path", photoHost: host, path: "   ", want: ""},
		{name: "relative path", photoHost: host, path: "uploads/attachments/1/a.jpg", want: host + "/uploads/attachments/1/a.jpg"},
		{name: "slashes trimmed", photoHost: host + "/", path: "/uploads/attachments/1/a.jpg", want: host + "/uploads/attachments/1/a.jpg"},
		{name: "https oauth url unchanged", photoHost: host, path: "https://lh3.googleusercontent.com/a/123", want: "https://lh3.googleusercontent.com/a/123"},
		{name: "http url unchanged", photoHost: host, path: "http://graph.facebook.com/123/picture", want: "http://graph.facebook.com/123/picture"},
		{name: "empty photoHost returns relative", photoHost: "", path: "uploads/attachments/1/a.jpg", want: "uploads/attachments/1/a.jpg"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, mediakit.ResolveURL(tc.photoHost, tc.path))
		})
	}
}
