// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime settings for the API process.
type Config struct {
	AppEnv          string
	APIPort         int
	DatabaseURL     string
	Timezone        string
	ShutdownTimeout time.Duration
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	cfg := Config{
		AppEnv:          valueOr(getenv("APP_ENV"), "development"),
		DatabaseURL:     getenv("DATABASE_URL"),
		Timezone:        valueOr(getenv("TIMEZONE"), "Asia/Bangkok"),
		ShutdownTimeout: 10 * time.Second,
	}

	port, err := strconv.Atoi(valueOr(getenv("API_PORT"), "8081"))
	if err != nil || port <= 0 || port > 65535 {
		return Config{}, fmt.Errorf("invalid API_PORT %q", getenv("API_PORT"))
	}
	cfg.APIPort = port

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if _, err := time.LoadLocation(cfg.Timezone); err != nil {
		return Config{}, fmt.Errorf("invalid TIMEZONE %q: %w", cfg.Timezone, err)
	}
	return cfg, nil
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
