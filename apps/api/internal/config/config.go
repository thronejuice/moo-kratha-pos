// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

const minSecretLength = 32

// Config holds all runtime settings for the API process.
type Config struct {
	AppEnv          string
	APIPort         int
	DatabaseURL     string
	Timezone        string
	ShutdownTimeout time.Duration

	JWTSecret    string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	CookieSecure bool

	// TimerWorkerEnabled starts the loop that raises session warnings; several API instances may run it at once.
	TimerWorkerEnabled  bool
	TimerWorkerInterval time.Duration
	// VAPID identity for Web Push; all three or none (push off).
	VAPIDPublicKey, VAPIDPrivateKey, VAPIDSubject string

	// UploadDir is where processed images are stored (a Docker volume in production).
	UploadDir string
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
		JWTSecret:       getenv("JWT_SECRET"),
		AccessTTL:       15 * time.Minute,
		RefreshTTL:      7 * 24 * time.Hour,
		UploadDir:       valueOr(getenv("UPLOAD_DIR"), "./uploads"),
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
	if len(cfg.JWTSecret) < minSecretLength {
		return Config{}, fmt.Errorf("JWT_SECRET is required and must be at least %d characters", minSecretLength)
	}

	// Secure cookies are the default. Browsers still accept them on http://localhost.
	secure, err := strconv.ParseBool(valueOr(getenv("COOKIE_SECURE"), "true"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid COOKIE_SECURE %q", getenv("COOKIE_SECURE"))
	}
	cfg.CookieSecure = secure

	workerOn, err := strconv.ParseBool(valueOr(getenv("TIMER_WORKER_ENABLED"), "true"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid TIMER_WORKER_ENABLED %q", getenv("TIMER_WORKER_ENABLED"))
	}
	cfg.TimerWorkerEnabled = workerOn
	cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject =
		getenv("VAPID_PUBLIC_KEY"), getenv("VAPID_PRIVATE_KEY"), getenv("VAPID_SUBJECT")
	if (cfg.VAPIDPublicKey == "") != (cfg.VAPIDPrivateKey == "") || (cfg.VAPIDPrivateKey == "") != (cfg.VAPIDSubject == "") {
		return Config{}, errors.New("set VAPID_PUBLIC_KEY, VAPID_PRIVATE_KEY and VAPID_SUBJECT together, or none")
	}
	cfg.TimerWorkerInterval, err = time.ParseDuration(valueOr(getenv("TIMER_WORKER_INTERVAL"), "1s"))
	if err != nil || cfg.TimerWorkerInterval < 100*time.Millisecond || cfg.TimerWorkerInterval > time.Minute {
		return Config{}, fmt.Errorf("invalid TIMER_WORKER_INTERVAL %q (between 100ms and 1m)", getenv("TIMER_WORKER_INTERVAL"))
	}
	return cfg, nil
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
