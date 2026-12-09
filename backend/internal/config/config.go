package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the server reads from the environment.
type Config struct {
	Env             string
	Addr            string
	DatabaseURL     string
	JWTSecret       []byte
	AccessTTL       time.Duration
	RefreshTTL      time.Duration
	StorageDriver   string // local | s3
	StorageDir      string
	S3Bucket        string
	S3Region        string
	S3Endpoint      string
	MaxUploadBytes  int64
	AllowedOrigins  []string
	CookieSecure    bool
	BootstrapEmail  string
	BootstrapPass   string
	BootstrapName   string
	TrustedProxyHdr bool
	// Class-test AI marking. AIProvider is "gemini", "openai", "compatible"
	// (any OpenAI-compatible service at AIBaseURL) or "claude"; AIEnabled is
	// true when one is configured.
	AIEnabled     bool
	AIProvider    string
	AIBaseURL     string
	AIAPIKey      string
	AIModel       string
	AIEffort      string
	ClassFileMaxB int64
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// Load validates the environment, failing fast on unsafe production settings.
func Load() (*Config, error) {
	c := &Config{
		Env:            env("APP_ENV", "development"),
		Addr:           env("ADDR", ":8080"),
		DatabaseURL:    env("DATABASE_URL", ""),
		JWTSecret:      []byte(env("JWT_SECRET", "")),
		AccessTTL:      time.Duration(atoi(env("ACCESS_TTL_MINUTES", "15"), 15)) * time.Minute,
		RefreshTTL:     time.Duration(atoi(env("REFRESH_TTL_HOURS", "168"), 168)) * time.Hour,
		StorageDriver:  env("STORAGE_DRIVER", "local"),
		StorageDir:     env("STORAGE_DIR", "/data/scripts"),
		S3Bucket:       env("S3_BUCKET", ""),
		S3Region:       env("S3_REGION", "eu-west-1"),
		S3Endpoint:     env("S3_ENDPOINT", ""),
		MaxUploadBytes: int64(atoi(env("MAX_UPLOAD_MB", "25"), 25)) << 20,
		CookieSecure:   env("COOKIE_SECURE", "true") == "true",
		BootstrapEmail: env("BOOTSTRAP_ADMIN_EMAIL", ""),
		BootstrapPass:  env("BOOTSTRAP_ADMIN_PASSWORD", ""),
		BootstrapName:  env("BOOTSTRAP_ADMIN_NAME", "Administrator"),
		// Only trust X-Forwarded-For when a known proxy sits in front.
		TrustedProxyHdr: env("TRUST_PROXY_HEADERS", "false") == "true",
		AIModel:         env("AI_MODEL", ""),
		AIEffort:        env("AI_EFFORT", "high"),
		ClassFileMaxB:   int64(atoi(env("CLASS_TEST_MAX_FILE_MB", "15"), 15)) << 20,
	}
	c.resolveAI()
	for _, o := range strings.Split(env("ALLOWED_ORIGINS", "http://localhost:5173"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		if c.Env == "production" {
			return nil, errors.New("JWT_SECRET must be at least 32 bytes in production")
		}
		// A random per-process secret, never a fixed one: a secret known from
		// the source code would let anyone sign an administrator's token.
		c.JWTSecret = []byte(randomSecret())
	}
	if c.Env == "production" {
		// The values shipped in .env.example are public; a deployment that
		// kept them could be signed into by anyone who has read the repo.
		if string(c.JWTSecret) == exampleJWTSecret {
			return nil, errors.New("JWT_SECRET is the example value from .env.example; generate a new one")
		}
		if c.BootstrapPass == exampleAdminPassword {
			return nil, errors.New("BOOTSTRAP_ADMIN_PASSWORD is the example value from .env.example; choose a new one")
		}
		if !c.CookieSecure {
			return nil, errors.New("COOKIE_SECURE must be true in production (the session cookie must only travel over HTTPS)")
		}
	}
	if c.StorageDriver == "s3" && c.S3Bucket == "" {
		return nil, errors.New("S3_BUCKET is required when STORAGE_DRIVER=s3")
	}
	return c, nil
}

// Example values from .env.example, refused in production.
const (
	exampleJWTSecret     = "local-dev-secret-change-me-0123456789abcdef"
	exampleAdminPassword = "change-me-please"
)

func randomSecret() string {
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func atoi(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// resolveAI picks the AI provider. AI_PROVIDER=auto (the default) uses the
// first key found: GEMINI_API_KEY (free tier), OPENAI_API_KEY, AI_BASE_URL
// (any OpenAI-compatible service, e.g. a local Ollama), ANTHROPIC_API_KEY.
func (c *Config) resolveAI() {
	gemini, openai := env("GEMINI_API_KEY", ""), env("OPENAI_API_KEY", "")
	anthropic, generic := env("ANTHROPIC_API_KEY", ""), env("AI_API_KEY", "")
	c.AIBaseURL = env("AI_BASE_URL", "")

	p := strings.ToLower(env("AI_PROVIDER", "auto"))
	if p == "auto" {
		switch {
		case gemini != "":
			p = "gemini"
		case openai != "":
			p = "openai"
		case c.AIBaseURL != "":
			p = "compatible"
		case anthropic != "":
			p = "claude"
		default:
			p = ""
		}
	}
	switch p {
	case "gemini", "google":
		p, c.AIAPIKey = "gemini", firstNonEmpty(gemini, generic)
		if c.AIBaseURL == "" {
			c.AIBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
		}
	case "openai":
		c.AIAPIKey = firstNonEmpty(openai, generic)
		if c.AIBaseURL == "" {
			c.AIBaseURL = "https://api.openai.com/v1"
		}
	case "compatible", "ollama", "groq", "openrouter":
		p, c.AIAPIKey = "compatible", firstNonEmpty(generic, openai)
	case "claude", "anthropic":
		p, c.AIAPIKey = "claude", firstNonEmpty(anthropic, generic)
		if c.AIModel == "" {
			c.AIModel = "claude-opus-5-5"
		}
	default:
		p = ""
	}
	c.AIProvider = p

	switch strings.ToLower(env("AI_GRADING", "auto")) {
	case "off", "false":
		c.AIEnabled = false
	case "on", "true":
		c.AIEnabled = p != ""
	default:
		// A compatible local server (Ollama) needs no key, only its URL.
		c.AIEnabled = p != "" && (c.AIAPIKey != "" || p == "compatible")
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
