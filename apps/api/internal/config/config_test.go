package config

import (
	"strings"
	"testing"
)

var validSecret = strings.Repeat("s", 32)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(env(map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": validSecret}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.APIPort != 8081 || cfg.AppEnv != "development" || cfg.Timezone != "Asia/Bangkok" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if !cfg.CookieSecure || cfg.AccessTTL.Minutes() != 15 || cfg.RefreshTTL.Hours() != 168 {
		t.Fatalf("unexpected auth defaults: %+v", cfg)
	}
}

func TestLoadTimerWorkerSettings(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": validSecret}
	cfg, err := load(env(base))
	if err != nil || !cfg.TimerWorkerEnabled || cfg.TimerWorkerInterval.Seconds() != 1 {
		t.Fatalf("defaults: %+v err=%v", cfg, err)
	}
	off := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": validSecret, "TIMER_WORKER_ENABLED": "false", "TIMER_WORKER_INTERVAL": "500ms"}
	cfg, err = load(env(off))
	if err != nil || cfg.TimerWorkerEnabled || cfg.TimerWorkerInterval.Milliseconds() != 500 {
		t.Fatalf("override: %+v err=%v", cfg, err)
	}
}

func TestLoadCookieSecureOverride(t *testing.T) {
	cfg, err := load(env(map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": validSecret, "COOKIE_SECURE": "false"}))
	if err != nil || cfg.CookieSecure {
		t.Fatalf("expected insecure cookies, got %+v err=%v", cfg, err)
	}
}

func TestLoadErrors(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": validSecret}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for key, val := range base {
			m[key] = val
		}
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	cases := map[string]map[string]string{
		"missing database url": with("DATABASE_URL", ""),
		"missing jwt secret":   with("JWT_SECRET", ""),
		"short jwt secret":     with("JWT_SECRET", "short"),
		"bad port":             with("API_PORT", "abc"),
		"port out of range":    with("API_PORT", "70000"),
		"bad timezone":         with("TIMEZONE", "Mars/Base"),
		"bad cookie flag":      with("COOKIE_SECURE", "maybe"),
		"bad worker flag":      with("TIMER_WORKER_ENABLED", "maybe"),
		"worker too fast":      with("TIMER_WORKER_INTERVAL", "1ms"),
		"worker not duration":  with("TIMER_WORKER_INTERVAL", "soon"),
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(env(vars)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestVAPIDKeysGoTogether(t *testing.T) {
	vars := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": strings.Repeat("s", 40), "VAPID_PUBLIC_KEY": "p"}
	if _, err := load(func(k string) string { return vars[k] }); err == nil || !strings.Contains(err.Error(), "VAPID") {
		t.Fatalf("a lone VAPID key must be refused, got %v", err)
	}
}
