package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

type DevLogConfig struct {
	SlowQueryMs int      `koanf:"slow_query_ms"`
	LogFile     string   `koanf:"log_file"`
	NoColor     bool     `koanf:"no_color"`
	RedactKeys  []string `koanf:"redact_keys"`
	SkipPaths   []string `koanf:"skip_paths"`
}

func (d DevLogConfig) SlowQueryLimit() time.Duration {
	if d.SlowQueryMs <= 0 {
		return 100 * time.Millisecond
	}
	return time.Duration(d.SlowQueryMs) * time.Millisecond
}

type envSecrets struct {
	AppEnv            string `env:"APP_ENV" envDefault:"development"`
	DatabaseURL       string `env:"DATABASE_URL,required"`
	JWTSecret         string `env:"JWT_SECRET,required"`
	GoogleClientID    string `env:"GOOGLE_CLIENT_ID,required"`
	FacebookAppID     string `env:"FACEBOOK_APP_ID"`
	FacebookAppSecret string `env:"FACEBOOK_APP_SECRET"`
	PhotoHost         string `env:"PHOTO_HOST"`

	DOSpacesEndpoint   string `env:"DO_SPACES_ENDPOINT"`
	DOSpacesRegion     string `env:"DO_SPACES_REGION"`
	DOSpacesBucket     string `env:"DO_SPACES_BUCKET"`
	DOSpacesAccessKey  string `env:"DO_SPACES_ACCESS_KEY"`
	DOSpacesSecretKey  string `env:"DO_SPACES_SECRET_KEY"`
	DOSpacesPublicHost string `env:"DO_SPACES_PUBLIC_HOST"`
}

type DefaultAvatarsConfig struct {
	FB string `koanf:"fb"`
	GG string `koanf:"gg"`
}

type yamlSettings struct {
	Server         serverYAML           `koanf:"server"`
	Auth           authYAML             `koanf:"auth"`
	DB             dbYAML               `koanf:"db"`
	Logging        loggingYAML          `koanf:"logging"`
	Media          mediaYAML            `koanf:"media"`
	DefaultAvatars DefaultAvatarsConfig `koanf:"default_avatars"`
}

type mediaYAML struct {
	PhotoHost string `koanf:"photo_host"`
}

type serverYAML struct {
	HTTPAddr       string   `koanf:"http_addr"`
	AllowedOrigins []string `koanf:"cors_allowed_origins"`
	SwaggerEnabled bool     `koanf:"swagger_enabled"`
}

type authYAML struct {
	JWTTTL string `koanf:"jwt_ttl"`
}

type loggingYAML struct {
	Level  string       `koanf:"level"`
	DevLog DevLogConfig `koanf:"devlog"`
}

type dbYAML struct {
	MaxConns        int32  `koanf:"max_conns"`
	MinConns        int32  `koanf:"min_conns"`
	MaxConnLifetime string `koanf:"max_conn_lifetime"`
	MaxConnIdleTime string `koanf:"max_conn_idle_time"`
}

type Config struct {
	AppEnv         string
	LogLevel       string
	HTTPAddr       string
	DatabaseURL    string
	JWTSecret      string
	JWTTTL         time.Duration
	AllowedOrigins []string
	SwaggerEnabled bool

	DBMaxConns        int32
	DBMinConns        int32
	DBMaxConnLifetime time.Duration
	DBMaxConnIdleTime time.Duration

	GoogleClientID    string
	FacebookAppID     string
	FacebookAppSecret string
	PhotoHost         string
	DefaultAvatars    DefaultAvatarsConfig

	DOSpacesEndpoint   string
	DOSpacesRegion     string
	DOSpacesBucket     string
	DOSpacesAccessKey  string
	DOSpacesSecretKey  string
	DOSpacesPublicHost string

	DevLog DevLogConfig
}

// HasDOSpaces reports whether all required DigitalOcean Spaces credentials and endpoints are configured.
func (c Config) HasDOSpaces() bool {
	return c.DOSpacesEndpoint != "" &&
		c.DOSpacesRegion != "" &&
		c.DOSpacesBucket != "" &&
		c.DOSpacesAccessKey != "" &&
		c.DOSpacesSecretKey != "" &&
		c.DOSpacesPublicHost != ""
}

func Load() (Config, error) {
	return LoadFromDir("config")
}

func LoadFromDir(configDir string) (Config, error) {
	if _, err := os.Stat(".env"); err == nil {
		_ = godotenv.Load(".env")
	}

	var secrets envSecrets
	if err := env.Parse(&secrets); err != nil {
		return Config{}, fmt.Errorf("parse env secrets: %w", err)
	}
	if secrets.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if secrets.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if secrets.GoogleClientID == "" {
		return Config{}, fmt.Errorf("GOOGLE_CLIENT_ID is required")
	}

	k := koanf.New(".")
	candidates := []string{
		filepath.Join(configDir, "settings.yml"),
		filepath.Join(configDir, "settings", secrets.AppEnv+".yml"),
		filepath.Join(configDir, "settings.local.yml"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			if err := k.Load(file.Provider(p), yaml.Parser()); err != nil {
				return Config{}, fmt.Errorf("load yaml %s: %w", p, err)
			}
		}
	}

	var s yamlSettings
	if err := k.Unmarshal("", &s); err != nil {
		return Config{}, fmt.Errorf("unmarshal settings: %w", err)
	}

	jwtTTL, err := parseDurationOrDefault(s.Auth.JWTTTL, 720*time.Hour)
	if err != nil {
		return Config{}, fmt.Errorf("invalid auth.jwt_ttl: %w", err)
	}
	maxLife, err := parseDurationOrDefault(s.DB.MaxConnLifetime, 30*time.Minute)
	if err != nil {
		return Config{}, fmt.Errorf("invalid db.max_conn_lifetime: %w", err)
	}
	maxIdle, err := parseDurationOrDefault(s.DB.MaxConnIdleTime, 5*time.Minute)
	if err != nil {
		return Config{}, fmt.Errorf("invalid db.max_conn_idle_time: %w", err)
	}

	httpAddr := s.Server.HTTPAddr
	if httpAddr == "" {
		httpAddr = ":8080"
	}
	logLevel := strings.ToLower(strings.TrimSpace(s.Logging.Level))
	if logLevel == "" {
		if secrets.AppEnv == "development" || secrets.AppEnv == "test" {
			logLevel = "debug"
		} else {
			logLevel = "info"
		}
	}
	if s.DB.MaxConns <= 0 {
		s.DB.MaxConns = 25
	}
	if s.DB.MinConns <= 0 {
		s.DB.MinConns = 5
	}
	if len(s.Server.AllowedOrigins) == 0 {
		s.Server.AllowedOrigins = []string{"*"}
	}

	photoHost := strings.TrimSpace(secrets.PhotoHost)
	if photoHost == "" {
		photoHost = strings.TrimSpace(s.Media.PhotoHost)
	}

	return Config{
		AppEnv:             secrets.AppEnv,
		LogLevel:           logLevel,
		HTTPAddr:           httpAddr,
		DatabaseURL:        secrets.DatabaseURL,
		JWTSecret:          secrets.JWTSecret,
		JWTTTL:             jwtTTL,
		AllowedOrigins:     s.Server.AllowedOrigins,
		SwaggerEnabled:     s.Server.SwaggerEnabled,
		DBMaxConns:         s.DB.MaxConns,
		DBMinConns:         s.DB.MinConns,
		DBMaxConnLifetime:  maxLife,
		DBMaxConnIdleTime:  maxIdle,
		GoogleClientID:     secrets.GoogleClientID,
		FacebookAppID:      secrets.FacebookAppID,
		FacebookAppSecret:  secrets.FacebookAppSecret,
		PhotoHost: photoHost,
		DefaultAvatars: DefaultAvatarsConfig{
			FB: strings.TrimSpace(s.DefaultAvatars.FB),
			GG: strings.TrimSpace(s.DefaultAvatars.GG),
		},
		DOSpacesEndpoint:   strings.TrimSpace(secrets.DOSpacesEndpoint),
		DOSpacesRegion:     strings.TrimSpace(secrets.DOSpacesRegion),
		DOSpacesBucket:     strings.TrimSpace(secrets.DOSpacesBucket),
		DOSpacesAccessKey:  strings.TrimSpace(secrets.DOSpacesAccessKey),
		DOSpacesSecretKey:  strings.TrimSpace(secrets.DOSpacesSecretKey),
		DOSpacesPublicHost: strings.TrimSpace(secrets.DOSpacesPublicHost),
		DevLog:             s.Logging.DevLog,
	}, nil
}

func parseDurationOrDefault(raw string, def time.Duration) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	return time.ParseDuration(raw)
}
