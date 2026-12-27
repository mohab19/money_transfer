// Package config loads runtime settings from the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the server needs to boot.
type Config struct {
	Port            string
	DatabaseURL     string
	APIKeys         []string
	LogLevel        slog.Level
	DBMaxConns      int32
	ShutdownTimeout time.Duration
}

// Load reads configuration from the environment and fails loudly on anything
// missing rather than starting a half-configured server.
func Load() (Config, error) {
	cfg := Config{
		Port:            env("PORT", "3000"),
		DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
		APIKeys:         splitList(os.Getenv("API_KEYS")),
		ShutdownTimeout: 10 * time.Second,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.APIKeys) == 0 {
		return Config{}, errors.New("API_KEYS is required (comma-separated list of bearer tokens)")
	}

	level, err := parseLevel(env("LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}
	cfg.LogLevel = level

	maxConns, err := strconv.ParseInt(env("DB_MAX_CONNS", "10"), 10, 32)
	if err != nil || maxConns < 1 {
		return Config{}, fmt.Errorf("DB_MAX_CONNS must be a positive integer, got %q", env("DB_MAX_CONNS", ""))
	}
	cfg.DBMaxConns = int32(maxConns)

	return cfg, nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be one of debug, info, warn, error; got %q", raw)
	}
}
