package config

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Host            string
	Port            int
	DatabaseURL     string
	DatabasePoolMax int
	JWTSecret       string
	JWTTTLMinutes   int
	CORSOrigins     []string
}

func Load() (Config, error) {
	loadDotEnv(".env")
	cfg := Config{
		Host:            env("SERVER_HOST", "0.0.0.0"),
		Port:            envInt("SERVER_PORT", 8080),
		DatabaseURL:     env("DATABASE_URL", ""),
		DatabasePoolMax: envInt("DATABASE_POOL_MAX", 20),
		JWTSecret:       env("JWT_SECRET", ""),
		JWTTTLMinutes:   envInt("JWT_TTL_MINUTES", 60),
		CORSOrigins:     splitEnv("CORS_ORIGINS", "http://localhost:5173"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET is required and must contain at least 32 characters")
	}
	if cfg.DatabasePoolMax < 1 || cfg.DatabasePoolMax > 100 {
		return Config{}, errors.New("DATABASE_POOL_MAX must be between 1 and 100")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitEnv(key, fallback string) []string {
	raw := env(key, fallback)
	values := make([]string, 0)
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			values = append(values, trimmed)
		}
	}
	return values
}

func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key != "" {
			if _, exists := os.LookupEnv(key); !exists {
				_ = os.Setenv(key, value)
			}
		}
	}
}
