package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port           string
	DBPath         string
	JWTSecret      string
	AIProvider     string
	AIAPIKey       string
	AIModel        string
	AIBaseURL      string
	AIMaxTokens    int
	AllowedOrigins string
	IndexWorkers   int
	DataDir        string
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:           envOrDefault("PORT", "8080"),
		DBPath:         envOrDefault("DB_PATH", "./data/codewiki.db"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		AIProvider:     envOrDefault("AI_PROVIDER", "openai"),
		AIAPIKey:      os.Getenv("AI_API_KEY"),
		AIModel:       envOrDefault("AI_MODEL", "gpt-4o-mini"),
		AIBaseURL:     os.Getenv("AI_BASE_URL"),
		AIMaxTokens:   envOrDefaultInt("AI_MAX_TOKENS", 4096),
		AllowedOrigins: envOrDefault("ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173"),
		IndexWorkers:  envOrDefaultInt("INDEX_WORKERS", 10),
		DataDir:       envOrDefault("DATA_DIR", "./data"),
	}

	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET environment variable is required")
	}

	return cfg, nil
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envOrDefaultInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}