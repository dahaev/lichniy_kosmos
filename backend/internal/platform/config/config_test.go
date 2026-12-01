package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"COSMOS_DATABASE_URL": "postgres://localhost/cosmos"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Env != EnvLocal {
		t.Errorf("Env = %q, want local", cfg.Env)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.DBMaxConns != 10 {
		t.Errorf("DBMaxConns = %d", cfg.DBMaxConns)
	}
	if cfg.LogLevel != slog.LevelInfo || cfg.LogFormat != LogJSON {
		t.Errorf("log = %v/%v", cfg.LogLevel, cfg.LogFormat)
	}
	if cfg.ShutdownTimeout != 30*time.Second || cfg.ReadyTimeout != 2*time.Second {
		t.Errorf("timeouts = %v/%v", cfg.ShutdownTimeout, cfg.ReadyTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"COSMOS_ENV":              "staging",
		"COSMOS_HTTP_ADDR":        "127.0.0.1:9000",
		"COSMOS_DATABASE_URL":     "postgres://localhost/cosmos",
		"COSMOS_DB_MAX_CONNS":     "4",
		"COSMOS_LOG_LEVEL":        "debug",
		"COSMOS_LOG_FORMAT":       "text",
		"COSMOS_SHUTDOWN_TIMEOUT": "90s",
		"COSMOS_READY_TIMEOUT":    "500ms",
		"COSMOS_ALLOWED_ORIGINS":  "https://example.test",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Env != EnvStaging || cfg.HTTPAddr != "127.0.0.1:9000" || cfg.DBMaxConns != 4 {
		t.Errorf("unexpected cfg: %+v", cfg)
	}
	if cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != LogText {
		t.Errorf("log = %v/%v", cfg.LogLevel, cfg.LogFormat)
	}
	if cfg.ShutdownTimeout != 90*time.Second || cfg.ReadyTimeout != 500*time.Millisecond {
		t.Errorf("timeouts = %v/%v", cfg.ShutdownTimeout, cfg.ReadyTimeout)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "missing database url",
			env:  map[string]string{},
			want: []string{"COSMOS_DATABASE_URL"},
		},
		{
			name: "all invalid values reported together",
			env: map[string]string{
				"COSMOS_DATABASE_URL":     "postgres://localhost/cosmos",
				"COSMOS_ENV":              "prod",
				"COSMOS_LOG_FORMAT":       "xml",
				"COSMOS_LOG_LEVEL":        "loud",
				"COSMOS_DB_MAX_CONNS":     "0",
				"COSMOS_SHUTDOWN_TIMEOUT": "-1s",
				"COSMOS_READY_TIMEOUT":    "soon",
			},
			want: []string{
				"COSMOS_ENV", "COSMOS_LOG_FORMAT", "COSMOS_LOG_LEVEL",
				"COSMOS_DB_MAX_CONNS", "COSMOS_SHUTDOWN_TIMEOUT", "COSMOS_READY_TIMEOUT",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("expected error")
			}
			for _, key := range tt.want {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err, key)
				}
			}
		})
	}
}

func TestDatabaseURLIsRedacted(t *testing.T) {
	cfg, err := Load(env(map[string]string{"COSMOS_DATABASE_URL": "postgres://u:topsecret@db/cosmos"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if strings.Contains(cfg.DatabaseURL.String(), "topsecret") {
		t.Error("DatabaseURL leaks through String()")
	}
}

func TestLoadTrustProxy(t *testing.T) {
	base := map[string]string{"COSMOS_DATABASE_URL": "postgres://u:p@h/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.TrustProxy {
		t.Fatalf("default TrustProxy = %v, %v; want false", cfg.TrustProxy, err)
	}
	base["COSMOS_TRUST_PROXY"] = "true"
	if cfg, err = Load(env(base)); err != nil || !cfg.TrustProxy {
		t.Fatalf("TrustProxy = %v, %v; want true", cfg.TrustProxy, err)
	}
	base["COSMOS_TRUST_PROXY"] = "maybe"
	if _, err = Load(env(base)); err == nil {
		t.Fatal("invalid COSMOS_TRUST_PROXY accepted")
	}
}

func TestLoadCreationGate(t *testing.T) {
	base := map[string]string{"COSMOS_DATABASE_URL": "postgres://localhost/cosmos"}
	cfg, err := Load(env(base))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.LegalReady || cfg.FeatureGeneration || cfg.FeatureCodeLogin || cfg.ConsentVersion != "" || !cfg.CookieSecure {
		t.Errorf("defaults must keep creation closed and cookies secure: %+v", cfg)
	}

	open := map[string]string{
		"COSMOS_DATABASE_URL":       "postgres://localhost/cosmos",
		"COSMOS_LEGAL_READY":        "true",
		"COSMOS_CONSENT_VERSION":    "local-test-1",
		"COSMOS_FEATURE_GENERATION": "true",
		"COSMOS_COOKIE_SECURE":      "false",
		"COSMOS_ALLOWED_ORIGINS":    "http://127.0.0.1:5173, http://localhost:5173",
	}
	cfg, err = Load(env(open))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.LegalReady || !cfg.FeatureGeneration || cfg.CookieSecure || len(cfg.AllowedOrigins) != 2 {
		t.Errorf("unexpected cfg: %+v", cfg)
	}

	for name, m := range map[string]map[string]string{
		"legal without consent": {"COSMOS_DATABASE_URL": "x", "COSMOS_LEGAL_READY": "true"},
		"production no origins": {"COSMOS_DATABASE_URL": "x", "COSMOS_ENV": "production"},
		"production insecure":   {"COSMOS_DATABASE_URL": "x", "COSMOS_ENV": "production", "COSMOS_ALLOWED_ORIGINS": "https://a.test", "COSMOS_COOKIE_SECURE": "false"},
		"bad bool":              {"COSMOS_DATABASE_URL": "x", "COSMOS_FEATURE_GENERATION": "yes please"},
	} {
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestLoadGeneration(t *testing.T) {
	base := map[string]string{"COSMOS_DATABASE_URL": "postgres://localhost/cosmos"}
	cfg, err := Load(env(base))
	if err != nil || cfg.GenerationProvider != ProviderNone || cfg.MockScenario != "success" || cfg.BlobDir == "" {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}
	local := map[string]string{"COSMOS_DATABASE_URL": "postgres://localhost/cosmos", "COSMOS_GENERATION_PROVIDER": "mock",
		"COSMOS_MOCK_SCENARIO": "paused", "COSMOS_MOCK_READING_DELAY": "0s", "COSMOS_MOCK_ILLUSTRATION_DELAY": "90s"}
	cfg, err = Load(env(local))
	if err != nil || cfg.MockScenario != "paused" || cfg.MockReadingDelay != 0 || cfg.MockIllustrationDelay.Seconds() != 90 {
		t.Fatalf("local mock: %+v %v", cfg, err)
	}
	for name, extra := range map[string]map[string]string{
		"mock in production": {"COSMOS_ENV": "production", "COSMOS_GENERATION_PROVIDER": "mock", "COSMOS_ALLOWED_ORIGINS": "https://x"},
		"unknown provider":   {"COSMOS_GENERATION_PROVIDER": "claude"},
		"unknown scenario":   {"COSMOS_MOCK_SCENARIO": "slow"},
		"negative delay":     {"COSMOS_MOCK_READING_DELAY": "-1s"},
	} {
		e := map[string]string{"COSMOS_DATABASE_URL": "postgres://localhost/cosmos"}
		for k, v := range extra {
			e[k] = v
		}
		if _, err := Load(env(e)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
