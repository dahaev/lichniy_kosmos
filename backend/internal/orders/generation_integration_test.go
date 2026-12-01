package orders_test

// Generation end to end on PostgreSQL (slice 8, ARCH §13.3–13.6, §13.9):
// a real order, the worker, MockProvider scenarios, results reads. These
// tests live next to the order tests so that the package runs them one
// after another: the worker claims any queued step in the shared database.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/artifacts"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation/providers/mock"
	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/results"
)

type genEnv struct {
	env
	blobs *artifacts.BlobStore
}

func newGenEnv(t *testing.T) genEnv {
	t.Helper()
	e := newEnv(t, openCfg())
	blobs, err := artifacts.NewBlobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := genEnv{env: e, blobs: blobs}
	ctx := context.Background()
	// Earlier tests and runs leave queued orders; a clean queue keeps the
	// scenarios about their own order. The global pause never leaks.
	if _, err := generation.ResumePaused(ctx, e.pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	g.drain(t, mock.ScenarioSuccess)
	t.Cleanup(func() { _, _ = generation.ResumePaused(context.Background(), e.pool, time.Now()) })
	return g
}

func (g genEnv) worker(t *testing.T, scenario string) *generation.Worker {
	t.Helper()
	p, err := mock.New(mock.Config{Scenario: scenario})
	if err != nil {
		t.Fatal(err)
	}
	return generation.NewWorker(g.pool, p, g.blobs, generation.WorkerConfig{
		Owner: "test-" + t.Name(), CallTimeout: 10 * time.Second, LeaseMargin: time.Second, Poll: time.Millisecond,
		RetryPause: 0, RecoverEvery: time.Hour,
	}, time.Now, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// drain runs the worker until the queue is empty.
func (g genEnv) drain(t *testing.T, scenario string) {
	t.Helper()
	w := g.worker(t, scenario)
	for i := 0; ; i++ {
		worked, err := w.RunOnce(context.Background())
		if err != nil {
			t.Fatalf("RunOnce: %v", err)
		}
		if !worked {
			return
		}
		if i > 5000 {
			t.Fatal("queue does not drain")
		}
	}
}

func (g genEnv) order(t *testing.T, p intake.Profile) (orderID, entitlementID string) {
	t.Helper()
	ent := g.login(t, g.newCodes(t, 1, true)[0])
	created, err := g.orders.Create(context.Background(), request(ent, fmt.Sprintf("key-gen-%d-0000000", time.Now().UnixNano()), p))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return created.ID, ent.ID
}

func (g genEnv) status(t *testing.T, orderID string) generation.Status {
	t.Helper()
	st, err := generation.StatusOf(context.Background(), g.pool, orderID)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// calls lists the provider calls of an order as "purpose:state".
func (g genEnv) calls(t *testing.T, orderID string) []string {
	t.Helper()
	rows, err := g.pool.Query(context.Background(), `
		SELECT c.purpose || ':' || c.state FROM generation.provider_calls c
		JOIN generation.steps s ON s.id = c.step_id WHERE s.order_id = $1 ORDER BY c.started_at, c.id`, orderID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (g genEnv) stepState(t *testing.T, orderID, kind string) (state, code string) {
	t.Helper()
	err := g.pool.QueryRow(context.Background(), `
		SELECT state, COALESCE(last_error_code, '') FROM generation.steps WHERE order_id = $1 AND kind = $2`,
		orderID, kind).Scan(&state, &code)
	if err != nil {
		t.Fatal(err)
	}
	return state, code
}

func equal(a, b []string) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

func TestGenerationSuccessPerChartMode(t *testing.T) {
	g := newGenEnv(t)
	ctx := context.Background()
	renderer := artifacts.NewPDFRenderer(os.Getenv("COSMOS_TYPST_BIN"), 2)
	typst := renderer.Available() == nil
	res := results.NewService(g.orders, g.pool, g.blobs, artifacts.NewPDFCache(g.pool, g.blobs, renderer, time.Now))

	profiles := map[string]intake.Profile{"known": knownProfile("Анна")}
	rng := knownProfile("Борис")
	rng.Time.AccuracyMinutes = 60
	rng.Time.Source = intake.SourceApproximate
	profiles["range"] = rng
	unknown := knownProfile("Вера")
	unknown.Time = intake.BirthTime{Kind: intake.KindUnknown}
	profiles["unknown"] = unknown

	for mode, p := range profiles {
		t.Run(mode, func(t *testing.T) {
			id, ent := g.order(t, p)
			if st := g.status(t, id); st.Status != generation.StatusQueued {
				t.Fatalf("before worker: %+v", st)
			}
			g.drain(t, mock.ScenarioSuccess)

			st := g.status(t, id)
			if st.Status != generation.StatusReady || !st.ReadingReady || !st.IllustrationReady {
				t.Fatalf("after worker: %+v", st)
			}
			if got := g.calls(t, id); !equal(got, []string{"reading:succeeded", "illustration:succeeded"}) {
				t.Errorf("calls = %v", got)
			}
			var words int
			var version string
			if err := g.pool.QueryRow(ctx, `SELECT word_count, schema_version FROM generation.readings WHERE order_id = $1`,
				id).Scan(&words, &version); err != nil {
				t.Fatal(err)
			}
			if words < generation.MinWords || words > generation.MaxWords || version != generation.ReadingSchemaVersion {
				t.Errorf("stored reading: %d words, %q", words, version)
			}

			reading, err := res.Reading(ctx, id, ent)
			if err != nil || len(reading.Sections) != 8 || reading.WordCount != words || len(reading.Questions) < 5 {
				t.Fatalf("Reading: %v %+v", err, reading.WordCount)
			}
			txt, err := res.File(ctx, id, ent, results.KindTXT)
			if err != nil || !bytes.Contains(txt.Body, []byte(reading.Summary)) {
				t.Fatalf("txt: %v", err)
			}
			img, err := res.File(ctx, id, ent, results.KindPNG)
			if err != nil {
				t.Fatalf("png: %v", err)
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(img.Body))
			if err != nil || cfg.Width != 1024 || cfg.Height != 1536 {
				t.Errorf("png: %dx%d %v", cfg.Width, cfg.Height, err)
			}
			view, err := res.Order(ctx, id, ent)
			if err != nil || view.TXT != results.FileAvailable || view.PNG != results.FileAvailable || view.PDF != results.FileAvailable {
				t.Errorf("files: %+v %v", view, err)
			}
			if typst {
				pdf, err := res.File(ctx, id, ent, results.KindPDF)
				if err != nil || !bytes.HasPrefix(pdf.Body, []byte("%PDF-")) || pdf.ContentType != "application/pdf" || pdf.Name != "razbor.pdf" {
					t.Fatalf("pdf: %v %q", err, pdf.Name)
				}
				var rows int
				var created time.Time
				if err := g.pool.QueryRow(ctx, `SELECT count(*), max(created_at) FROM artifacts.order_artifacts WHERE order_id = $1 AND kind = 'pdf'`,
					id).Scan(&rows, &created); err != nil || rows != 1 {
					t.Fatalf("pdf cache rows: %d %v", rows, err)
				}
				// The second download comes from the cache: same bytes, no new render.
				again, err := res.File(ctx, id, ent, results.KindPDF)
				var after time.Time
				_ = g.pool.QueryRow(ctx, `SELECT created_at FROM artifacts.order_artifacts WHERE order_id = $1`, id).Scan(&after)
				if err != nil || !bytes.Equal(again.Body, pdf.Body) || !after.Equal(created) {
					t.Errorf("pdf cache: %v", err)
				}
			} else {
				t.Log("typst is not installed: PDF rendering is not checked")
			}

			// Reopening is a free read: the same text, no new call.
			again, err := res.Reading(ctx, id, ent)
			if err != nil || again.Summary != reading.Summary {
				t.Errorf("reopen: %v", err)
			}
			g.drain(t, mock.ScenarioSuccess)
			if got := g.calls(t, id); len(got) != 2 {
				t.Errorf("reopen made calls: %v", got)
			}
			// Another entitlement does not see the text.
			if _, err := res.Reading(ctx, id, "00000000-0000-7000-8000-000000000000"); err == nil {
				t.Error("foreign entitlement read the text")
			}
		})
	}
}

func TestGenerationTextHasNoPersonalData(t *testing.T) {
	g := newGenEnv(t)
	id, _ := g.order(t, knownProfile("Зинаида"))
	g.drain(t, mock.ScenarioSuccess)
	var content string
	if err := g.pool.QueryRow(context.Background(), `SELECT content::text FROM generation.readings WHERE order_id = $1`,
		id).Scan(&content); err != nil {
		t.Fatal(err)
	}
	for _, pii := range []string{"Зинаида", "Москва", "1990", "14:30", "524901"} {
		if bytes.Contains([]byte(content), []byte(pii)) {
			t.Errorf("reading contains %q", pii)
		}
	}
}

func TestGenerationScenarios(t *testing.T) {
	g := newGenEnv(t)
	ctx := context.Background()

	t.Run("rate limited retries once automatically", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioRateLimited)
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("status %+v", st)
		}
		want := []string{"reading:failed_definitive", "reading:succeeded", "illustration:succeeded"}
		if got := g.calls(t, id); !equal(got, want) {
			t.Errorf("calls = %v, want %v", got, want)
		}
	})

	t.Run("definite refusal waits for the owner", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioRetryable)
		if st := g.status(t, id); st.Status != generation.StatusFailedRetryable || st.CanResume {
			t.Fatalf("status %+v", st)
		}
		g.drain(t, mock.ScenarioSuccess) // nothing is retried automatically
		if got := g.calls(t, id); len(got) != 1 {
			t.Fatalf("automatic retry: %v", got)
		}
		if _, err := generation.Requeue(ctx, g.pool, id, generation.KindReading, false, time.Now()); err != nil {
			t.Fatal(err)
		}
		g.drain(t, mock.ScenarioRetryable) // second call of the step succeeds
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("after requeue %+v", st)
		}
	})

	t.Run("configuration refusal pauses the whole queue", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioPaused)
		st := g.status(t, id)
		if st.Status != generation.StatusNeedsReview || st.StopReason != "paused" || st.SupportReference != "" {
			t.Fatalf("status %+v", st)
		}
		other, _ := g.order(t, knownProfile("Борис"))
		if worked, err := g.worker(t, mock.ScenarioSuccess).RunOnce(ctx); worked || err != nil {
			t.Fatalf("paused queue claimed a step: %v %v", worked, err)
		}
		if n, err := generation.ResumePaused(ctx, g.pool, time.Now()); err != nil || n != 1 {
			t.Fatalf("resume: %d %v", n, err)
		}
		g.drain(t, mock.ScenarioSuccess)
		for _, o := range []string{id, other} {
			if st := g.status(t, o); st.Status != generation.StatusReady {
				t.Errorf("%s after resume: %+v", o, st)
			}
		}
	})

	t.Run("unknown outcome is never repeated automatically", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioUncertain)
		st := g.status(t, id)
		if st.Status != generation.StatusNeedsReview || st.StopReason != "review" || st.SupportReference == "" {
			t.Fatalf("status %+v", st)
		}
		if got := g.calls(t, id); !equal(got, []string{"reading:uncertain"}) {
			t.Fatalf("calls = %v", got)
		}
		if _, err := generation.Requeue(ctx, g.pool, id, generation.KindReading, false, time.Now()); !errors.Is(err, generation.ErrAckRequired) {
			t.Fatalf("requeue without ack: %v", err)
		}
		if _, err := generation.Requeue(ctx, g.pool, id, generation.KindReading, true, time.Now()); err != nil {
			t.Fatal(err)
		}
		g.drain(t, mock.ScenarioUncertain)
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("after acknowledged requeue %+v", st)
		}
	})

	t.Run("invalid answer stops for review", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioInvalid)
		if state, code := g.stepState(t, id, generation.KindReading); state != generation.StateNeedsReview || code != "invalid_response" {
			t.Fatalf("step %s %s", state, code)
		}
		if got := g.calls(t, id); !equal(got, []string{"reading:succeeded"}) {
			t.Errorf("calls = %v (a paid invalid answer is still a finished call)", got)
		}
		if st := g.status(t, id); st.ReadingReady || st.Status != generation.StatusNeedsReview {
			t.Errorf("status %+v", st)
		}
	})

	t.Run("short text gets one expansion", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioShortOnce)
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("status %+v", st)
		}
		want := []string{"reading:succeeded", "expansion:succeeded", "illustration:succeeded"}
		if got := g.calls(t, id); !equal(got, want) {
			t.Errorf("calls = %v, want %v", got, want)
		}
	})

	t.Run("short expansion stops for review", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		g.drain(t, mock.ScenarioShort)
		if state, code := g.stepState(t, id, generation.KindReading); state != generation.StateNeedsReview || code != "short_response" {
			t.Fatalf("step %s %s", state, code)
		}
		if got := g.calls(t, id); !equal(got, []string{"reading:succeeded", "expansion:succeeded"}) {
			t.Errorf("calls = %v", got)
		}
	})
}

func TestGenerationRecovery(t *testing.T) {
	g := newGenEnv(t)
	ctx := context.Background()
	expire := func(t *testing.T, orderID string) string {
		t.Helper()
		var stepID string
		if err := g.pool.QueryRow(ctx, `
			UPDATE generation.steps SET state = 'running', lease_owner = 'crashed', lease_until = now() - interval '1 minute', attempts = 1
			WHERE order_id = $1 AND kind = 'reading' RETURNING id`, orderID).Scan(&stepID); err != nil {
			t.Fatal(err)
		}
		return stepID
	}
	recoverLeases := func(t *testing.T) {
		t.Helper()
		if _, err := g.worker(t, mock.ScenarioSuccess).Recover(ctx); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("crash before the reservation requeues", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		expire(t, id)
		recoverLeases(t)
		if state, _ := g.stepState(t, id, generation.KindReading); state != generation.StateQueued {
			t.Fatalf("state %s", state)
		}
		g.drain(t, mock.ScenarioSuccess)
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("status %+v", st)
		}
	})

	t.Run("crash during the call needs review", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		stepID := expire(t, id)
		if _, err := g.pool.Exec(ctx, `
			INSERT INTO generation.provider_calls (id, step_id, purpose, provider, model, request_sha256, state, started_at)
			VALUES (gen_random_uuid(), $1, 'reading', 'mock', 'mock-reading-1', '\x00', 'started', now())`, stepID); err != nil {
			t.Fatal(err)
		}
		recoverLeases(t)
		if state, code := g.stepState(t, id, generation.KindReading); state != generation.StateNeedsReview || code != "interrupted_during_call" {
			t.Fatalf("step %s %s", state, code)
		}
		if got := g.calls(t, id); !equal(got, []string{"reading:uncertain"}) {
			t.Errorf("calls = %v", got)
		}
		g.drain(t, mock.ScenarioSuccess)
		if got := g.calls(t, id); len(got) != 1 {
			t.Errorf("repeated a possibly paid call: %v", got)
		}
	})

	t.Run("saved answer is validated without a new call", func(t *testing.T) {
		id, _ := g.order(t, knownProfile("Анна"))
		// A full answer saved to the blob store before the process stopped.
		p, _ := mock.New(mock.Config{Scenario: mock.ScenarioSuccess})
		var facts []byte
		if err := g.pool.QueryRow(ctx, `SELECT input FROM generation.jobs WHERE order_id = $1`, id).Scan(&facts); err != nil {
			t.Fatal(err)
		}
		raw, err := p.Generate(ctx, generation.Request{Purpose: generation.PurposeReading, Facts: facts})
		if err != nil {
			t.Fatal(err)
		}
		sha, err := g.blobs.Put(raw)
		if err != nil {
			t.Fatal(err)
		}
		stepID := expire(t, id)
		if _, err := g.pool.Exec(ctx, `
			INSERT INTO generation.provider_calls (id, step_id, purpose, provider, model, request_sha256, state, raw_sha256, started_at)
			VALUES (gen_random_uuid(), $1, 'reading', 'mock', 'mock-reading-1', '\x00', 'started', $2, now())`, stepID, sha); err != nil {
			t.Fatal(err)
		}
		recoverLeases(t)
		g.drain(t, mock.ScenarioUncertain) // a new reading call would fail: the saved answer must be used
		if st := g.status(t, id); st.Status != generation.StatusReady {
			t.Fatalf("status %+v", st)
		}
		if got := g.calls(t, id); !equal(got, []string{"reading:succeeded", "illustration:succeeded"}) {
			t.Errorf("calls = %v", got)
		}
	})
}
