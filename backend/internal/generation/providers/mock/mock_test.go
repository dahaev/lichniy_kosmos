package mock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
)

// goldenFacts are the ASTRO-02 golden charts without their time basis, as
// orders hands them to generation.
func goldenFacts(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	files, err := filepath.Glob("../../../../testdata/charts/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("golden charts: %v", err)
	}
	out := map[string]json.RawMessage{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if c, ok := m["chart"]; ok {
			if err := json.Unmarshal(c, &m); err != nil {
				t.Fatal(err)
			}
		}
		delete(m, "time_basis")
		facts, _ := json.Marshal(m)
		out[filepath.Base(f)] = facts
	}
	return out
}

// randomFacts builds a synthetic chart: random signs, aspects, houses.
func randomFacts(r *rand.Rand, mode string) json.RawMessage {
	var bodies []map[string]any
	for _, p := range planets {
		lon := r.Float64() * 360
		b := map[string]any{"id": p.id, "reference_longitude": lon, "sign": signAt(lon).id,
			"possible_signs": []string{signAt(lon).id}, "retrograde": r.IntN(3) == 0}
		if mode == "unknown" && p.id == "moon" && r.IntN(2) == 0 {
			b["possible_signs"] = []string{signAt(lon).id, signAt(lon + 30).id}
		}
		bodies = append(bodies, b)
	}
	kinds := []string{"conjunction", "sextile", "square", "trine", "opposition"}
	var aspects []map[string]any
	for i := 0; i < 10; i++ {
		for j := i + 1; j < 10; j++ {
			if r.IntN(5) == 0 {
				aspects = append(aspects, map[string]any{"a": planets[i].id, "b": planets[j].id, "kind": kinds[r.IntN(5)]})
			}
		}
	}
	c := map[string]any{"version": "natal/2", "mode": mode, "bodies": bodies, "aspects": aspects, "warnings": []any{}}
	if mode == "known" {
		asc := r.Float64() * 360
		var houses []map[string]any
		for i := range 12 {
			houses = append(houses, map[string]any{"number": i + 1, "longitude": float64(int(asc+float64(i)*30) % 360)})
		}
		c["houses"] = houses
		c["angles"] = map[string]float64{"asc": asc, "mc": float64(int(asc+270) % 360), "dsc": float64(int(asc+180) % 360), "ic": float64(int(asc+90) % 360)}
	}
	out, _ := json.Marshal(c)
	return out
}

func TestComposePassesValidator(t *testing.T) {
	check := func(t *testing.T, facts json.RawMessage) int {
		t.Helper()
		doc, err := compose(facts, false)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(doc)
		_, n, err := generation.ParseReading(raw, facts)
		if err != nil {
			t.Fatalf("validator: %v", err)
		}
		return n
	}
	for name, facts := range goldenFacts(t) {
		t.Run(name, func(t *testing.T) { t.Logf("%d words", check(t, facts)) })
	}
	r := rand.New(rand.NewPCG(1, 2))
	lo, hi := 1<<30, 0
	for i := range 600 {
		mode := []string{"known", "range", "unknown"}[i%3]
		n := check(t, randomFacts(r, mode))
		lo, hi = min(lo, n), max(hi, n)
	}
	t.Logf("random charts: %d–%d words", lo, hi)
}

func TestComposeDiffersBetweenCharts(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	a, _ := compose(randomFacts(r, "known"), false)
	b, _ := compose(randomFacts(r, "known"), false)
	if a.Sections[1].Text == b.Sections[1].Text || a.Summary == b.Summary {
		t.Error("two different charts produced the same chapter")
	}
	// Paragraphs inside one reading never repeat.
	seen := map[string]bool{}
	for _, s := range a.Sections {
		for _, p := range strings.Split(s.Text, "\n\n") {
			if seen[p] {
				t.Errorf("repeated paragraph: %.60s", p)
			}
			seen[p] = true
		}
	}
}

func TestComposeMentionsOnlyCalculatedPoints(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, mode := range []string{"range", "unknown"} {
		doc, _ := compose(randomFacts(r, mode), false)
		raw, _ := json.Marshal(doc)
		for _, word := range []string{"Асцендент в знаке", "дом, а это сфера", "angle:", "house:"} {
			if bytes.Contains(raw, []byte(word)) {
				t.Errorf("%s reading mentions %q without houses", mode, word)
			}
		}
	}
}

func TestScenarios(t *testing.T) {
	facts := randomFacts(rand.New(rand.NewPCG(7, 8)), "known")
	ctx := context.Background()
	req := generation.Request{Purpose: generation.PurposeReading, Facts: facts}
	tests := []struct {
		scenario string
		kind     generation.RefusalKind
		other    bool
		parseErr error
	}{
		{scenario: ScenarioSuccess},
		{scenario: ScenarioRateLimited, kind: generation.RefusalRateLimited},
		{scenario: ScenarioRetryable, kind: generation.RefusalDefinitive},
		{scenario: ScenarioPaused, kind: generation.RefusalConfig},
		{scenario: ScenarioUncertain, other: true},
		{scenario: ScenarioInvalid, parseErr: generation.ErrReadingInvalid},
		{scenario: ScenarioShort, parseErr: generation.ErrReadingShort},
		{scenario: ScenarioShortOnce, parseErr: generation.ErrReadingShort},
	}
	for _, tt := range tests {
		t.Run(tt.scenario, func(t *testing.T) {
			p, err := New(Config{Scenario: tt.scenario})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := p.Generate(ctx, req)
			var refusal *generation.Refusal
			switch {
			case tt.kind != 0:
				if !errors.As(err, &refusal) || refusal.Kind != tt.kind {
					t.Fatalf("err = %v, want refusal %d", err, tt.kind)
				}
			case tt.other:
				if err == nil || errors.As(err, &refusal) {
					t.Fatalf("err = %v, want an unclassified error", err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if _, _, perr := generation.ParseReading(raw, facts); !errors.Is(perr, tt.parseErr) && (tt.parseErr != nil || perr != nil) {
					t.Fatalf("parse = %v, want %v", perr, tt.parseErr)
				}
			}
			// The second call of the step succeeds, except for short.
			again := req
			again.PriorCalls = 1
			if tt.scenario == ScenarioShortOnce {
				again.Purpose = generation.PurposeExpansion
			}
			raw, err = p.Generate(ctx, again)
			if err != nil {
				t.Fatal(err)
			}
			_, _, perr := generation.ParseReading(raw, facts)
			if tt.scenario == ScenarioShort {
				if !errors.Is(perr, generation.ErrReadingShort) {
					t.Fatalf("short expansion parse = %v", perr)
				}
			} else if perr != nil {
				t.Fatalf("retry parse = %v", perr)
			}
		})
	}
}

func TestIllustrationPlates(t *testing.T) {
	p, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	for i, data := range p.plates {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != generation.IllustrationWidth || cfg.Height != generation.IllustrationHeight {
			t.Errorf("plate %d: %dx%d, %v", i, cfg.Width, cfg.Height, err)
		}
	}
	raw, err := p.Generate(context.Background(), generation.Request{Purpose: generation.PurposeIllustration, VisualConcept: "x"})
	if err != nil || len(raw) == 0 {
		t.Fatalf("illustration: %v", err)
	}
}
