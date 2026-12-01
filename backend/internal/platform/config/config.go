// Package config loads process configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/secret"
)

// Environment names the deployment the process runs in.
type Environment string

// Supported environments.
const (
	EnvLocal      Environment = "local"
	EnvTest       Environment = "test"
	EnvStaging    Environment = "staging"
	EnvProduction Environment = "production"
)

// LogFormat selects the slog handler.
type LogFormat string

// Supported log formats.
const (
	LogJSON LogFormat = "json"
	LogText LogFormat = "text"
)

// Config is the full process configuration. It is built once in main and
// passed down explicitly.
type Config struct {
	Env             Environment
	HTTPAddr        string
	DatabaseURL     secret.String
	DBMaxConns      int32
	LogLevel        slog.Level
	LogFormat       LogFormat
	ShutdownTimeout time.Duration
	ReadyTimeout    time.Duration
	// TrustProxy takes the client address for rate limits from
	// X-Forwarded-For; only behind the production Caddy.
	TrustProxy bool

	// Code secrets (hex, ARCH §10.2); required by serve and admin codes.
	CodeLookupKey secret.String
	CodeVaultKey  secret.String

	// Creation gate (§11.3, Q12): LegalReady and FeatureGeneration must both
	// be true and ConsentVersion set, or POST /orders answers 403.
	LegalReady        bool
	ConsentVersion    string
	FeatureCodeLogin  bool
	FeatureGeneration bool

	// CookieSecure: `__Host-lk_sid` with Secure (default). Local http
	// development may turn it off.
	CookieSecure bool
	// AllowedOrigins is the Origin allow list for state-changing calls
	// (§9.4); required outside local and test.
	AllowedOrigins []string

	// Generation (ARCH §13.9). GenerationProvider is "" (no worker calls)
	// or "mock"; mock is refused in staging and production (decision 43).
	GenerationProvider string
	// BlobDir is the local blob volume: illustrations and raw provider
	// responses (§14).
	BlobDir string
	// TypstBin is the Typst CLI that renders the PDF atlas (§14, Q6).
	TypstBin string
	// MockScenario and the mock delays drive MockProvider in local and test
	// stands without code changes.
	MockScenario          string
	MockReadingDelay      time.Duration
	MockIllustrationDelay time.Duration
}

// Generation providers.
const (
	ProviderNone = ""
	ProviderMock = "mock"
)

// MockScenarios lists the MockProvider scenarios (§13.9, decision 43).
var MockScenarios = []string{"success", "rate_limited", "retryable", "paused", "uncertain", "invalid", "short", "short_once"}

// Load reads configuration through getenv (os.Getenv in production, a map in tests).
// All problems are reported together so a misconfigured deploy fails once, loudly.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Env:             Environment(valueOr(getenv, "COSMOS_ENV", string(EnvLocal))),
		HTTPAddr:        valueOr(getenv, "COSMOS_HTTP_ADDR", ":8080"),
		DatabaseURL:     secret.New(getenv("COSMOS_DATABASE_URL")),
		LogFormat:       LogFormat(valueOr(getenv, "COSMOS_LOG_FORMAT", string(LogJSON))),
		DBMaxConns:      10,
		ShutdownTimeout: 30 * time.Second,
		ReadyTimeout:    2 * time.Second,

		GenerationProvider:    strings.TrimSpace(getenv("COSMOS_GENERATION_PROVIDER")),
		BlobDir:               valueOr(getenv, "COSMOS_BLOB_DIR", "var/blobs"),
		TypstBin:              valueOr(getenv, "COSMOS_TYPST_BIN", "typst"),
		MockScenario:          valueOr(getenv, "COSMOS_MOCK_SCENARIO", "success"),
		MockReadingDelay:      8 * time.Second,
		MockIllustrationDelay: 5 * time.Second,
	}

	var errs []error

	switch cfg.Env {
	case EnvLocal, EnvTest, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("COSMOS_ENV: unknown environment %q", cfg.Env))
	}

	if cfg.DatabaseURL.IsZero() {
		errs = append(errs, errors.New("COSMOS_DATABASE_URL: required"))
	}

	switch cfg.LogFormat {
	case LogJSON, LogText:
	default:
		errs = append(errs, fmt.Errorf("COSMOS_LOG_FORMAT: want json or text, got %q", cfg.LogFormat))
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(valueOr(getenv, "COSMOS_LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("COSMOS_LOG_LEVEL: %w", err))
	}

	if v := getenv("COSMOS_TRUST_PROXY"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("COSMOS_TRUST_PROXY: want true or false, got %q", v))
		}
		cfg.TrustProxy = b
	}

	cfg.CodeLookupKey = secret.New(strings.TrimSpace(getenv("COSMOS_CODE_LOOKUP_KEY")))
	cfg.CodeVaultKey = secret.New(strings.TrimSpace(getenv("COSMOS_CODE_VAULT_KEY")))
	cfg.ConsentVersion = strings.TrimSpace(getenv("COSMOS_CONSENT_VERSION"))
	cfg.CookieSecure = true
	bools := []struct {
		key string
		dst *bool
	}{
		{key: "COSMOS_LEGAL_READY", dst: &cfg.LegalReady},
		{key: "COSMOS_FEATURE_CODE_LOGIN", dst: &cfg.FeatureCodeLogin},
		{key: "COSMOS_FEATURE_GENERATION", dst: &cfg.FeatureGeneration},
		{key: "COSMOS_COOKIE_SECURE", dst: &cfg.CookieSecure},
	}
	for _, b := range bools {
		v := strings.TrimSpace(getenv(b.key))
		if v == "" {
			continue
		}
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: want true or false, got %q", b.key, v))
			continue
		}
		*b.dst = parsed
	}
	if cfg.LegalReady && cfg.ConsentVersion == "" {
		errs = append(errs, errors.New("COSMOS_CONSENT_VERSION: required when COSMOS_LEGAL_READY=true"))
	}
	for o := range strings.SplitSeq(getenv("COSMOS_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, o)
		}
	}
	if len(cfg.AllowedOrigins) == 0 && (cfg.Env == EnvStaging || cfg.Env == EnvProduction) {
		errs = append(errs, errors.New("COSMOS_ALLOWED_ORIGINS: required in staging and production"))
	}
	if !cfg.CookieSecure && (cfg.Env == EnvStaging || cfg.Env == EnvProduction) {
		errs = append(errs, errors.New("COSMOS_COOKIE_SECURE: must be true in staging and production"))
	}

	if v := getenv("COSMOS_DB_MAX_CONNS"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("COSMOS_DB_MAX_CONNS: want positive integer, got %q", v))
		} else {
			cfg.DBMaxConns = int32(n)
		}
	}

	durations := []struct {
		key string
		dst *time.Duration
	}{
		{key: "COSMOS_SHUTDOWN_TIMEOUT", dst: &cfg.ShutdownTimeout},
		{key: "COSMOS_READY_TIMEOUT", dst: &cfg.ReadyTimeout},
	}
	for _, d := range durations {
		v := getenv(d.key)
		if v == "" {
			continue
		}
		parsed, err := time.ParseDuration(v)
		if err != nil || parsed <= 0 {
			errs = append(errs, fmt.Errorf("%s: want positive duration, got %q", d.key, v))
			continue
		}
		*d.dst = parsed
	}

	switch cfg.GenerationProvider {
	case ProviderNone:
	case ProviderMock:
		if cfg.Env == EnvStaging || cfg.Env == EnvProduction {
			errs = append(errs, errors.New("COSMOS_GENERATION_PROVIDER: mock is available only in local and test"))
		}
	default:
		errs = append(errs, fmt.Errorf("COSMOS_GENERATION_PROVIDER: want empty or mock, got %q", cfg.GenerationProvider))
	}
	if !slices.Contains(MockScenarios, cfg.MockScenario) {
		errs = append(errs, fmt.Errorf("COSMOS_MOCK_SCENARIO: want one of %s, got %q", strings.Join(MockScenarios, ", "), cfg.MockScenario))
	}
	for _, d := range []struct {
		key string
		dst *time.Duration
	}{
		{key: "COSMOS_MOCK_READING_DELAY", dst: &cfg.MockReadingDelay},
		{key: "COSMOS_MOCK_ILLUSTRATION_DELAY", dst: &cfg.MockIllustrationDelay},
	} {
		v := strings.TrimSpace(getenv(d.key))
		if v == "" {
			continue
		}
		parsed, err := time.ParseDuration(v)
		if err != nil || parsed < 0 || parsed > 10*time.Minute {
			errs = append(errs, fmt.Errorf("%s: want duration from 0s to 10m, got %q", d.key, v))
			continue
		}
		*d.dst = parsed
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func valueOr(getenv func(string) string, key, fallback string) string {
	if v := strings.TrimSpace(getenv(key)); v != "" {
		return v
	}
	return fallback
}
