// Package app is the composition root: it wires platform services and module
// adapters together and owns the process lifecycle of every cosmos role.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/artifacts"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/ephemeris"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation/providers/mock"
	"github.com/dahaev/lichniy_kosmos/backend/internal/httpapi"
	"github.com/dahaev/lichniy_kosmos/backend/internal/identity"
	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/config"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/ratelimit"
	"github.com/dahaev/lichniy_kosmos/backend/internal/results"
	"github.com/dahaev/lichniy_kosmos/backend/migrations"
)

var errPendingMigrations = errors.New("database schema has pending migrations")

// Serve runs the HTTP API until ctx is cancelled, then shuts down gracefully.
// withWorker also runs the generation worker in the same process (ARCH §3).
func Serve(ctx context.Context, cfg config.Config, log *slog.Logger, withWorker bool) error {
	pool, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	migrator, err := postgres.NewMigrator(pool, migrations.FS)
	if err != nil {
		return err
	}
	defer func() { _ = migrator.Close() }()

	directory := places.NewStore(pool)
	checker, err := intake.NewChecker(directory, time.Now)
	if err != nil {
		return err
	}
	warnIfNoPlaces(ctx, directory, log)

	keys, err := codeKeys(cfg)
	if err != nil {
		return err
	}
	eph, err := ephemeris.New()
	if err != nil {
		return fmt.Errorf("ephemeris: %w", err)
	}
	blobs, err := artifacts.NewBlobStore(cfg.BlobDir)
	if err != nil {
		return err
	}
	pdfRenderer := artifacts.NewPDFRenderer(cfg.TypstBin, 2)
	if err := pdfRenderer.Available(); err != nil {
		log.Warn("pdf atlas unavailable until typst is installed", "bin", cfg.TypstBin, "err", err)
	}
	pdfs := artifacts.NewPDFCache(pool, blobs, pdfRenderer, time.Now)
	accessSvc := access.NewService(pool, keys, time.Now)
	ordersSvc := orders.NewService(pool, checker, eph, orders.Config{
		Open:           cfg.LegalReady && cfg.FeatureGeneration,
		ConsentVersion: cfg.ConsentVersion,
	}, time.Now)
	log.Info("order creation gate",
		slog.Bool("legal_ready", cfg.LegalReady), slog.Bool("generation", cfg.FeatureGeneration),
		slog.Bool("code_login", cfg.FeatureCodeLogin))

	handler := httpapi.NewHandler(httpapi.Options{
		Logger:       log,
		ReadyTimeout: cfg.ReadyTimeout,
		Checks: []httpapi.Check{
			{Name: "postgres", Run: pool.Ping},
			{Name: "migrations", Run: func(ctx context.Context) error {
				pending, err := migrator.HasPending(ctx)
				if err != nil {
					return err
				}
				if pending {
					return errPendingMigrations
				}
				return nil
			}},
		},
		Public: httpapi.PublicConfig{
			Environment:    string(cfg.Env),
			Features:       httpapi.Features{CodeLogin: cfg.FeatureCodeLogin, Generation: cfg.FeatureGeneration},
			ConsentVersion: cfg.ConsentVersion,
			LegalReady:     cfg.LegalReady,
		},
		Places:   directory,
		Profiles: checker,
		// Search runs on each typed letter (debounced); a review check runs once.
		PlaceLimit:   ratelimit.New(120, time.Minute, time.Now),
		ProfileLimit: ratelimit.New(30, time.Minute, time.Now),
		TrustProxy:   cfg.TrustProxy,

		Sessions:         identity.NewSessions(pool, time.Now),
		Access:           accessSvc,
		CodeLogin:        cfg.FeatureCodeLogin,
		Orders:           ordersSvc,
		Results:          results.NewService(ordersSvc, pool, blobs, pdfs),
		Cookie:           httpapi.CookieConfig{Secure: cfg.CookieSecure},
		CodeLimit:        ratelimit.NewStore(pool, time.Now),
		OrderCreateLimit: ratelimit.New(30, time.Minute, time.Now),
		// SCR-06 polls every few seconds; the margin covers several tabs.
		OrderReadLimit: ratelimit.New(240, time.Minute, time.Now),
		AllowedOrigins: cfg.AllowedOrigins,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	workerDone := make(chan struct{})
	if withWorker {
		worker, err := newWorker(cfg, pool, blobs, log)
		if err != nil {
			return err
		}
		go func() {
			defer close(workerDone)
			worker.Run(ctx)
		}()
	} else {
		close(workerDone)
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("http server listening", slog.String("addr", cfg.HTTPAddr), slog.String("env", string(cfg.Env)))
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down", slog.Duration("timeout", cfg.ShutdownTimeout))
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	select {
	case <-workerDone:
	case <-shutdownCtx.Done():
		log.Warn("generation worker did not stop in time; its lease will be recovered")
	}
	return nil
}

// Work runs only the generation worker (`cosmos worker`).
func Work(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	pool, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	blobs, err := artifacts.NewBlobStore(cfg.BlobDir)
	if err != nil {
		return err
	}
	worker, err := newWorker(cfg, pool, blobs, log)
	if err != nil {
		return err
	}
	worker.Run(ctx)
	return nil
}

// newWorker selects the provider by configuration (decision 42).
func newWorker(cfg config.Config, pool *pgxpool.Pool, blobs *artifacts.BlobStore, log *slog.Logger) (*generation.Worker, error) {
	if cfg.GenerationProvider != config.ProviderMock {
		return nil, errors.New("generation worker: COSMOS_GENERATION_PROVIDER is not set (only mock exists before slice 9)")
	}
	provider, err := mock.New(mock.Config{
		Scenario: cfg.MockScenario, ReadingDelay: cfg.MockReadingDelay, IllustrationDelay: cfg.MockIllustrationDelay,
	})
	if err != nil {
		return nil, err
	}
	log.Info("generation provider", slog.String("provider", "mock"), slog.String("scenario", cfg.MockScenario),
		slog.Duration("reading_delay", cfg.MockReadingDelay), slog.Duration("illustration_delay", cfg.MockIllustrationDelay))
	host, _ := os.Hostname()
	callTimeout := max(cfg.MockReadingDelay, cfg.MockIllustrationDelay) + time.Minute
	return generation.NewWorker(pool, provider, blobs, generation.WorkerConfig{
		Owner:        fmt.Sprintf("%s/%d", host, os.Getpid()),
		CallTimeout:  callTimeout,
		LeaseMargin:  30 * time.Second,
		Poll:         time.Second,
		RetryPause:   10 * time.Second,
		RecoverEvery: time.Minute,
	}, time.Now, log.With(slog.String("role", "worker"))), nil
}

// warnIfNoPlaces makes an empty directory visible at start: search then
// finds nothing until `cosmos places import` runs.
func warnIfNoPlaces(ctx context.Context, store *places.Store, log *slog.Logger) {
	n, err := store.Count(ctx)
	switch {
	case err != nil:
		log.Warn("place directory unavailable", slog.Any("error", err))
	case n == 0:
		log.Warn("place directory is empty; run `cosmos places import <dir>`")
	default:
		log.Info("place directory loaded", slog.Int64("places", n))
	}
}

// ImportPlaces replaces the place directory with a GeoNames dump from dir.
func ImportPlaces(ctx context.Context, cfg config.Config, out io.Writer, args []string) error {
	if len(args) != 2 || args[0] != "import" {
		return errors.New("usage: cosmos places import <geonames-dir>")
	}
	files, closer, err := places.OpenDump(args[1])
	if err != nil {
		return err
	}
	defer func() { _ = closer.Close() }()

	entries, stats, err := places.ParseGeoNames(files)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New("places: the dump has no usable places; nothing replaced")
	}

	pool, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := places.NewStore(pool).Replace(ctx, entries); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "imported %d places, %d search terms; %d without a Russian name, %d skipped for time zone, %d skipped rows\n",
		stats.Places, stats.Terms, stats.WithoutRussian, stats.BadTimeZone, stats.Skipped)
	return err
}

// Migrate runs `migrate up` or `migrate status` and prints the outcome to out.
func Migrate(ctx context.Context, cfg config.Config, out io.Writer, args []string) error {
	if len(args) != 1 || (args[0] != "up" && args[0] != "status") {
		return errors.New("usage: cosmos migrate up|status")
	}

	pool, err := postgres.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	migrator, err := postgres.NewMigrator(pool, migrations.FS)
	if err != nil {
		return err
	}
	defer func() { _ = migrator.Close() }()

	if args[0] == "up" {
		applied, err := migrator.Up(ctx)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			_, err = fmt.Fprintln(out, "no pending migrations")
			return err
		}
		for _, line := range applied {
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
		return nil
	}

	statuses, err := migrator.Status(ctx)
	if err != nil {
		return err
	}
	for _, s := range statuses {
		state := "pending"
		if s.Applied {
			state = "applied"
		}
		if _, err := fmt.Fprintf(out, "%05d  %-8s %s\n", s.Version, state, s.Source); err != nil {
			return err
		}
	}
	return nil
}

func codeKeys(cfg config.Config) (access.Keys, error) {
	if cfg.CodeLookupKey.IsZero() || cfg.CodeVaultKey.IsZero() {
		return access.Keys{}, errors.New("COSMOS_CODE_LOOKUP_KEY and COSMOS_CODE_VAULT_KEY are required (hex, 32 bytes)")
	}
	keys, err := access.ParseKeys(cfg.CodeLookupKey.Reveal(), cfg.CodeVaultKey.Reveal())
	if err != nil {
		return access.Keys{}, fmt.Errorf("configuration: %w", err)
	}
	return keys, nil
}
