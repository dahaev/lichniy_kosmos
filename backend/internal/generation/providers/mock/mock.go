// Package mock is MockProvider (ARCH §13.9, decisions 41–43, 47): the only
// generation provider of the integration MVP. It writes a realistic Russian
// reading from the order's chart facts and returns one of the prepared PNG
// plates for the illustration. Scenarios reproduce the provider outcomes of
// §13.4 so the reservation protocol, the validator and the computed statuses
// run exactly as with a paid provider. It is refused in staging and
// production by configuration.
package mock

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
)

// Scenarios (decision 43). The failing ones fail only the first call of a
// step, so a retry (automatic for rate_limited, by the owner for the rest)
// shows the way out.
const (
	ScenarioSuccess     = "success"
	ScenarioRateLimited = "rate_limited" // 429 → one automatic retry → success
	ScenarioRetryable   = "retryable"    // 400 → failed_retryable → owner requeue → success
	ScenarioPaused      = "paused"       // quota → paused + global pause → owner resume → success
	ScenarioUncertain   = "uncertain"    // connection lost → needs_review, never repeated automatically
	ScenarioInvalid     = "invalid"      // answer not matching the schema → needs_review
	ScenarioShort       = "short"        // short text, short expansion → needs_review
	ScenarioShortOnce   = "short_once"   // short text → one expansion → accepted
)

//go:embed illustrations/*.png
var plates embed.FS

// Config selects the scenario and the simulated durations.
type Config struct {
	Scenario          string
	ReadingDelay      time.Duration
	IllustrationDelay time.Duration
}

// Provider is MockProvider.
type Provider struct {
	cfg    Config
	plates [][]byte
}

// New returns MockProvider with its prepared plates loaded.
func New(cfg Config) (*Provider, error) {
	names, err := fs.Glob(plates, "illustrations/*.png")
	if err != nil {
		return nil, fmt.Errorf("mock: illustration plates: %w", err)
	}
	if len(names) == 0 {
		return nil, errors.New("mock: no illustration plates")
	}
	slices.Sort(names)
	p := &Provider{cfg: cfg}
	for _, name := range names {
		data, err := plates.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("mock: plate %s: %w", name, err)
		}
		p.plates = append(p.plates, data)
	}
	return p, nil
}

// Name implements generation.Provider.
func (p *Provider) Name() string { return "mock" }

// Model implements generation.Provider.
func (p *Provider) Model() string { return "mock-reading-1" }

// errConnectionLost stands for a timeout or a broken connection after the
// request was sent: the outcome is unknown.
var errConnectionLost = errors.New("mock: connection lost after the request was sent")

// Generate implements generation.Provider.
func (p *Provider) Generate(ctx context.Context, req generation.Request) ([]byte, error) {
	delay := p.cfg.ReadingDelay
	if req.Purpose == generation.PurposeIllustration {
		delay = p.cfg.IllustrationDelay
	}
	if req.Purpose == generation.PurposeExpansion {
		delay /= 2
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(delay):
	}

	if req.Purpose == generation.PurposeIllustration {
		sum := sha256.Sum256([]byte(req.VisualConcept))
		return p.plates[int(sum[0])%len(p.plates)], nil
	}

	first := req.PriorCalls == 0
	switch p.cfg.Scenario {
	case ScenarioRateLimited:
		if first {
			return nil, &generation.Refusal{Kind: generation.RefusalRateLimited, Code: "rate_limited"}
		}
	case ScenarioRetryable:
		if first {
			return nil, &generation.Refusal{Kind: generation.RefusalDefinitive, Code: "bad_request"}
		}
	case ScenarioPaused:
		if first {
			return nil, &generation.Refusal{Kind: generation.RefusalConfig, Code: "quota_exhausted"}
		}
	case ScenarioUncertain:
		if first {
			return nil, errConnectionLost
		}
	case ScenarioInvalid:
		if first {
			return []byte(`{"schema_version":"reading/1","summary":"Ответ оборвался на середине","sections":[`), nil
		}
	}

	short := p.cfg.Scenario == ScenarioShort ||
		(p.cfg.Scenario == ScenarioShortOnce && req.Purpose == generation.PurposeReading)
	doc, err := compose(req.Facts, short)
	if err != nil {
		// A real provider would answer something; an unreadable chart is
		// a definite refusal of parameters (§13.4: 400/422).
		return nil, &generation.Refusal{Kind: generation.RefusalDefinitive, Code: "invalid_facts"}
	}
	return json.Marshal(doc)
}
