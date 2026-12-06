package config

import "testing"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.APIPort != 8081 || cfg.AppEnv != "development" || cfg.Timezone != "Asia/Bangkok" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"missing database url": {},
		"bad port":             {"DATABASE_URL": "postgres://x", "API_PORT": "abc"},
		"port out of range":    {"DATABASE_URL": "postgres://x", "API_PORT": "70000"},
		"bad timezone":         {"DATABASE_URL": "postgres://x", "TIMEZONE": "Mars/Base"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(env(vars)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
