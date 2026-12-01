package ephemeris

import (
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
)

// Golden JPL Horizons set (ASTRO-01 §4, §9); only files are read, no network.
const (
	dataDir = "../../../testdata/ephemeris/horizons"
	// maxErrArcsec is the ASTRO-01 acceptance criterion: one arcminute.
	maxErrArcsec = 60.0
	// regressionArcsec guards the measured ASTRO-01 accuracy (max 20.1″) with
	// a numeric, not bitwise, margin.
	regressionArcsec = 25.0
	// refSpeedHalf matches the Horizons request: reference speeds use ±1 hour.
	refSpeedHalf = 1.0 / 24
	// signMargin is the approved sign-boundary warning margin.
	signMargin = 0.02
)

var bodyNames = [natal.BodyCount]string{"Sun", "Moon", "Mercury", "Venus", "Mars", "Jupiter", "Saturn", "Uranus", "Neptune", "Pluto"}

type goldenEpoch struct {
	id       int
	category string
	body     string
	jd       float64
	speedRef bool
}

func readCSV(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(dataDir, name))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return recs[1:]
}

func num(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

// jdKey matches JDs written with 8 decimals against Horizons' 9 decimals.
func jdKey(jd float64) int64 { return int64(math.Round(jd * 1e6)) }

func loadEpochs(t *testing.T) []goldenEpoch {
	t.Helper()
	var out []goldenEpoch
	for _, r := range readCSV(t, "epochs.csv") {
		id, err := strconv.Atoi(r[0])
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, goldenEpoch{id: id, category: r[1], body: r[2], jd: num(t, r[3]), speedRef: r[4] == "true"})
	}
	return out
}

func loadRef(t *testing.T, b natal.Body) map[int64]float64 {
	t.Helper()
	ref := make(map[int64]float64)
	for _, r := range readCSV(t, bodyNames[b]+".csv") {
		ref[jdKey(num(t, r[0]))] = num(t, r[1])
	}
	return ref
}

func newEngine(t testing.TB) *Engine {
	t.Helper()
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestHorizonsLongitudes(t *testing.T) {
	epochs := loadEpochs(t)
	if len(epochs) != 196 {
		t.Fatalf("golden set has %d epochs, want 196", len(epochs))
	}
	e := newEngine(t)
	var report strings.Builder
	report.WriteString("\n| Body | N | max ″ | mean ″ | p99 ″ | API sign mismatches (unwarned) |\n|---|---|---|---|---|---|\n")
	for _, b := range natal.Bodies {
		ref := loadRef(t, b)
		var errs []float64
		mismatch, unwarned := 0, 0
		for _, ep := range epochs {
			want, ok := ref[jdKey(ep.jd)]
			if !ok {
				t.Fatalf("%s: no reference for epoch %d", b, ep.id)
			}
			p, err := e.PositionTT(b, ep.jd)
			if err != nil {
				t.Fatal(err)
			}
			if p.Longitude < 0 || p.Longitude >= 360 {
				t.Fatalf("%s: longitude %v outside [0, 360)", b, p.Longitude)
			}
			errs = append(errs, math.Abs(natal.Wrap(p.Longitude-want))*3600)
			// Any disagreement of the published sign with JPL must be covered
			// by sign_boundary, decided from the full-precision longitude.
			if natal.APISign(p.Longitude) != natal.APISign(want) {
				mismatch++
				if !natal.NearSignBoundary(p.Longitude, signMargin) {
					unwarned++
				}
			}
		}
		maxV, mean, p99 := summary(errs)
		fmt.Fprintf(&report, "| %s | %d | %.2f | %.2f | %.2f | %d (%d) |\n", b, len(errs), maxV, mean, p99, mismatch, unwarned)
		if maxV > maxErrArcsec {
			t.Errorf("%s: max error %.2f″ exceeds the %.0f″ criterion", b, maxV, maxErrArcsec)
		} else if maxV > regressionArcsec {
			t.Errorf("%s: max error %.2f″ regressed beyond %.0f″", b, maxV, regressionArcsec)
		}
		if unwarned > 0 {
			t.Errorf("%s: %d sign mismatches not covered by sign_boundary", b, unwarned)
		}
	}
	t.Log(report.String())
}

func TestHorizonsSpeeds(t *testing.T) {
	epochs := loadEpochs(t)
	e := newEngine(t)
	var report strings.Builder
	report.WriteString("\n| Body | N | max |Δv| °/day | sign disagreements at station / elsewhere |\n|---|---|---|---|\n")
	for _, b := range natal.Bodies {
		ref := loadRef(t, b)
		var maxD float64
		n, near, far := 0, 0, 0
		for _, ep := range epochs {
			if !ep.speedRef {
				continue
			}
			lo, okLo := ref[jdKey(ep.jd-refSpeedHalf)]
			hi, okHi := ref[jdKey(ep.jd+refSpeedHalf)]
			if !okLo || !okHi {
				t.Fatalf("%s: no speed reference for epoch %d", b, ep.id)
			}
			want := natal.Wrap(hi-lo) / (2 * refSpeedHalf)
			p, err := e.PositionTT(b, ep.jd)
			if err != nil {
				t.Fatal(err)
			}
			n++
			maxD = max(maxD, math.Abs(p.Speed-want))
			if (p.Speed < 0) != (want < 0) {
				if ep.category == "station" && ep.body == bodyNames[b] {
					near++
				} else {
					far++
				}
			}
		}
		fmt.Fprintf(&report, "| %s | %d | %.2e | %d / %d |\n", b, n, maxD, near, far)
		// ASTRO-01 measured at most 5.1e-4 °/day (Mercury).
		if maxD > 1e-3 {
			t.Errorf("%s: speed error %.2e °/day exceeds 1e-3", b, maxD)
		}
		if far > 0 {
			t.Errorf("%s: %d retrograde-sign disagreements away from a station", b, far)
		}
	}
	t.Log(report.String())
}

func TestHorizonsSiderealTime(t *testing.T) {
	e := newEngine(t)
	var pre, post []float64
	for _, r := range readCSV(t, "sidereal.csv") {
		jd := num(t, r[0])
		s, err := e.SkyUT(jd)
		if err != nil {
			t.Fatal(err)
		}
		d := math.Abs(natal.Wrap(s.SiderealTime-num(t, r[1])*15)) * 3600
		if jd < 2437684.5 { // 1962-01-01: before it Horizons UT is UT1
			pre = append(pre, d)
		} else {
			post = append(post, d)
		}
	}
	m1, _, _ := summary(pre)
	m2, _, _ := summary(post)
	t.Logf("GAST vs Horizons: 1900–1961 max %.3f″ (N=%d); 1962–2030 max %.3f″ (N=%d, UT1−UTC not modelled)", m1, len(pre), m2, len(post))
	if m1 > 1 {
		t.Errorf("GAST error before 1962 %.3f″ exceeds 1″", m1)
	}
	if m2 > 14 { // |UT1−UTC| ≤ 0.9 s = 13.5″ of rotation
		t.Errorf("GAST error after 1962 %.3f″ exceeds the UT1−UTC envelope", m2)
	}
}

// iau2006MeanObliquity is the IAU 2006 polynomial, an independent formula.
func iau2006MeanObliquity(jdTT float64) float64 {
	t := (jdTT - j2000) / 36525
	asec := 84381.406 + t*(-46.836769+t*(-0.0001831+t*(0.00200340+t*(-0.000000576+t*-0.0000000434))))
	return asec / 3600
}

func TestTrueObliquityNearIAU2006(t *testing.T) {
	e := newEngine(t)
	for jd := 2415020.5; jd <= 2462867.5; jd += 97 {
		s, err := e.SkyUT(jd)
		if err != nil {
			t.Fatal(err)
		}
		// True − mean obliquity is nutation in obliquity, below 10″.
		if d := math.Abs(s.Obliquity - iau2006MeanObliquity(jd+DeltaT(jd)/86400)); d > 12.0/3600 {
			t.Errorf("JD %.1f: true obliquity deviates %.2f″ from the IAU 2006 mean", jd, d*3600)
		}
	}
}

func TestDeltaTWithinHorizonsEnvelope(t *testing.T) {
	var worst float64
	for _, r := range readCSV(t, "sidereal.csv") {
		worst = max(worst, math.Abs(DeltaT(num(t, r[0]))-num(t, r[2])))
	}
	t.Logf("ΔT engine (Espenak–Meeus) vs Horizons: max %.2f s", worst)
	if worst > 10 { // ASTRO-01 §4: up to 9.07 s in 1962–2030
		t.Errorf("ΔT deviates %.2f s from Horizons", worst)
	}
}

func TestSpeedUnwrapsAcrossZero(t *testing.T) {
	e := newEngine(t)
	// Find a moment when the Moon crosses 0° and check the speed stays ≈ +13°/day.
	at := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	prev, err := e.Position(natal.Moon, at)
	if err != nil {
		t.Fatal(err)
	}
	for range 24 * 30 {
		at = at.Add(time.Hour)
		p, err := e.Position(natal.Moon, at)
		if err != nil {
			t.Fatal(err)
		}
		if p.Longitude < prev.Longitude { // crossed 0°
			if p.Speed < 10 || p.Speed > 16 || prev.Speed < 10 || prev.Speed > 16 {
				t.Fatalf("Moon speed near 0°: %v, %v °/day", prev.Speed, p.Speed)
			}
			return
		}
		prev = p
	}
	t.Fatal("the Moon did not cross 0° within 30 days")
}

func TestUnknownBody(t *testing.T) {
	e := newEngine(t)
	for _, b := range []natal.Body{-1, natal.BodyCount} {
		if _, err := e.Position(b, time.Now()); !errors.Is(err, ErrUnknownBody) {
			t.Errorf("Body(%d): got %v, want ErrUnknownBody", b, err)
		}
	}
}

// TestConcurrentEqualsSequential: the adapter has no shared mutable state
// besides the engine's mutex-guarded Pluto cache.
func TestConcurrentEqualsSequential(t *testing.T) {
	e := newEngine(t)
	at := func(i int) time.Time {
		return time.Date(1900+i*4, time.Month(i%12+1), 1+i%28, i%24, 0, 0, 0, time.UTC)
	}
	want := make([][natal.BodyCount]natal.Position, 32)
	for i := range want {
		for _, b := range natal.Bodies {
			p, err := e.Position(b, at(i))
			if err != nil {
				t.Fatal(err)
			}
			want[i][b] = p
		}
	}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for i := range want {
				i := (i + g) % len(want)
				for _, b := range natal.Bodies {
					p, err := e.Position(b, at(i))
					if err != nil || p != want[i][b] {
						t.Errorf("goroutine %d: %s at %v: %+v (%v), want %+v", g, b, at(i), p, err, want[i][b])
					}
				}
			}
		})
	}
	wg.Wait()
}

func summary(e []float64) (maxV, mean, p99 float64) {
	e = slices.Clone(e)
	slices.Sort(e)
	var sum float64
	for _, v := range e {
		sum += v
	}
	return e[len(e)-1], sum / float64(len(e)), e[int(math.Ceil(0.99*float64(len(e))))-1]
}

func BenchmarkPositionsTenBodies(b *testing.B) {
	e := newEngine(b)
	at := time.Date(1990, time.June, 15, 12, 0, 0, 0, time.UTC)
	for b.Loop() {
		for _, body := range natal.Bodies {
			if _, err := e.Position(body, at); err != nil {
				b.Fatal(err)
			}
		}
	}
}
