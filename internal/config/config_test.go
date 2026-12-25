package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/config"
)

func TestLoad_FailsWhenRequiredVarsMissing(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("GOOGLE_CLIENT_ID", "")

	_, err := config.Load()
	require.Error(t, err)
}

func TestLoadFromDir_MergesSettingsAndLocalOverrides(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "settings"), 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.yml"), []byte(`
server:
  http_addr: ":8080"
  cors_allowed_origins:
    - "http://localhost:3000"
auth:
  jwt_ttl: "720h"
db:
  max_conns: 25
  min_conns: 5
  max_conn_lifetime: "30m"
  max_conn_idle_time: "5m"
logging:
  level: "info"
  devlog:
    slow_query_ms: 100
    redact_keys: ["token"]
    skip_paths: ["/up"]
`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings", "development.yml"), []byte(`
server:
  http_addr: ":3001"
logging:
  level: "debug"
  devlog:
    log_file: "log/development.log"
    no_color: false
`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.local.yml"), []byte(`
logging:
  devlog:
    slow_query_ms: 250
`), 0o644))

	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "test-google-client-id")

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "development", cfg.AppEnv)
	require.Equal(t, ":3001", cfg.HTTPAddr)
	require.Equal(t, "debug", cfg.LogLevel)
	require.Equal(t, 720*time.Hour, cfg.JWTTTL)
	require.Equal(t, int32(25), cfg.DBMaxConns)
	require.Equal(t, 250, cfg.DevLog.SlowQueryMs)
	require.Equal(t, "log/development.log", cfg.DevLog.LogFile)
	require.False(t, cfg.DevLog.NoColor)
	require.Equal(t, []string{"token"}, cfg.DevLog.RedactKeys)
}

func TestLoadFromDir_ProductionDefaults(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "settings"), 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.yml"), []byte(`
server:
  http_addr: ":8080"
logging:
  level: "info"
  devlog:
    slow_query_ms: 100
`), 0o644))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings", "production.yml"), []byte(`
logging:
  level: "info"
  devlog:
    no_color: true
`), 0o644))

	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "test-google-client-id")

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "production", cfg.AppEnv)
	require.Equal(t, ":8080", cfg.HTTPAddr)
	require.Equal(t, "info", cfg.LogLevel)
	require.True(t, cfg.DevLog.NoColor)
}

func TestLoadFromDir_PhotoHostDefaultAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "settings"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.yml"), []byte(`
server:
  http_addr: ":8080"
media:
  photo_host: "https://obook-assets.sgp1.cdn.digitaloceanspaces.com"
`), 0o644))

	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "test-google-client-id")

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "https://obook-assets.sgp1.cdn.digitaloceanspaces.com", cfg.PhotoHost)

	t.Setenv("PHOTO_HOST", "https://cdn.example.com")
	cfg, err = config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example.com", cfg.PhotoHost)
}

func TestLoadFromDir_DefaultAvatars(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "settings"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.yml"), []byte(`
server:
  http_addr: ":8080"
default_avatars:
  fb: "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/fb_avatar.png"
  gg: "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/gg_avatar.png"
`), 0o644))

	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "test-google-client-id")

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/fb_avatar.png", cfg.DefaultAvatars.FB)
	require.Equal(t, "https://obook-assets.sgp1.cdn.digitaloceanspaces.com/gg_avatar.png", cfg.DefaultAvatars.GG)
}

func TestLoadDOSpacesConfig(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "settings"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.yml"), []byte(`
server:
  http_addr: ":8080"
`), 0o644))

	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:5432/ob_v2_test?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "test-google-client-id")

	t.Setenv("DO_SPACES_ENDPOINT", "")
	t.Setenv("DO_SPACES_REGION", "")
	t.Setenv("DO_SPACES_BUCKET", "")
	t.Setenv("DO_SPACES_ACCESS_KEY", "")
	t.Setenv("DO_SPACES_SECRET_KEY", "")
	t.Setenv("DO_SPACES_PUBLIC_HOST", "")

	cfg, err := config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "", cfg.DOSpacesEndpoint)
	require.Equal(t, "", cfg.DOSpacesRegion)
	require.Equal(t, "", cfg.DOSpacesBucket)
	require.Equal(t, "", cfg.DOSpacesAccessKey)
	require.Equal(t, "", cfg.DOSpacesSecretKey)
	require.Equal(t, "", cfg.DOSpacesPublicHost)
	require.False(t, cfg.HasDOSpaces())

	// Partial configuration still returns false for HasDOSpaces()
	t.Setenv("DO_SPACES_ENDPOINT", "https://sgp1.digitaloceanspaces.com")
	t.Setenv("DO_SPACES_REGION", "sgp1")
	t.Setenv("DO_SPACES_BUCKET", "obook-assets")
	t.Setenv("DO_SPACES_ACCESS_KEY", "access-key")
	t.Setenv("DO_SPACES_SECRET_KEY", "secret-key")

	cfg, err = config.LoadFromDir(dir)
	require.NoError(t, err)
	require.False(t, cfg.HasDOSpaces())

	// All 6 env vars set -> populated and HasDOSpaces() == true
	t.Setenv("DO_SPACES_PUBLIC_HOST", "https://obook-assets.sgp1.cdn.digitaloceanspaces.com")

	cfg, err = config.LoadFromDir(dir)
	require.NoError(t, err)
	require.Equal(t, "https://sgp1.digitaloceanspaces.com", cfg.DOSpacesEndpoint)
	require.Equal(t, "sgp1", cfg.DOSpacesRegion)
	require.Equal(t, "obook-assets", cfg.DOSpacesBucket)
	require.Equal(t, "access-key", cfg.DOSpacesAccessKey)
	require.Equal(t, "secret-key", cfg.DOSpacesSecretKey)
	require.Equal(t, "https://obook-assets.sgp1.cdn.digitaloceanspaces.com", cfg.DOSpacesPublicHost)
	require.True(t, cfg.HasDOSpaces())
}
