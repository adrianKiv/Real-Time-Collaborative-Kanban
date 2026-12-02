package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds every runtime setting the API needs.
type Config struct {
	AppEnv         string
	Port           string
	AllowedOrigins []string
	TrustedProxies []string
	Database       DatabaseConfig
	JWT            JWTConfig
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

type JWTConfig struct {
	Secret string
	// TTL is the access-token lifetime. It is short (30 minutes by default)
	// because a stolen token stops working quickly; long sessions are carried
	// by the rotating refresh token instead.
	TTL time.Duration
	// RefreshTTL is the lifetime of a refresh token (30 days by default).
	RefreshTTL time.Duration
}

// DSN builds a lib/pq style keyword connection string.
func (d DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password='%s' dbname=%s sslmode=%s TimeZone=UTC",
		d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode,
	)
}

// Load reads .env (optional) then the process environment.
func Load() (*Config, error) {
	_ = godotenv.Load() // .env is optional; real env vars always win

	cfg := &Config{
		AppEnv: env("APP_ENV", "development"),
		Port:   env("PORT", "8080"),
		Database: DatabaseConfig{
			Host:     env("DB_HOST", "localhost"),
			Port:     env("DB_PORT", "5431"),
			User:     env("DB_USER", "postgres"),
			Password: env("DB_PASSWORD", "postgres"),
			Name:     env("DB_NAME", "kanban"),
			SSLMode:  env("DB_SSLMODE", "disable"),
		},
		JWT: JWTConfig{
			Secret:     env("JWT_SECRET", ""),
			TTL:        accessTTL(),
			RefreshTTL: time.Duration(envInt("REFRESH_TTL_HOURS", 24*30)) * time.Hour,
		},
		AllowedOrigins: splitAndTrim(env("ALLOWED_ORIGINS", "http://localhost:5173")),
		// Empty by default: gin then ignores X-Forwarded-For and uses the socket
		// address, which keeps rate limiting honest. Set TRUSTED_PROXIES only
		// when the API really sits behind a reverse proxy you control.
		TrustedProxies: splitAndTrim(env("TRUSTED_PROXIES", "")),
	}

	if cfg.JWT.Secret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}

	return cfg, nil
}

func (c *Config) IsProduction() bool {
	return c.AppEnv == "production"
}

// accessTTL keeps short-lived access tokens. JWT_TTL_MINUTES is the knob;
// JWT_TTL_HOURS is still honoured so existing deployments do not silently
// change behaviour.
func accessTTL() time.Duration {
	if _, ok := os.LookupEnv("JWT_TTL_MINUTES"); ok {
		return time.Duration(envInt("JWT_TTL_MINUTES", 30)) * time.Minute
	}
	if _, ok := os.LookupEnv("JWT_TTL_HOURS"); ok {
		return time.Duration(envInt("JWT_TTL_HOURS", 72)) * time.Hour
	}
	return 30 * time.Minute
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func splitAndTrim(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
