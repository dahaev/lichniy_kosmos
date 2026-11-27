package astro01

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"sync"
	"testing"
	"time"

	astronomy "github.com/codermana/astronomy-go"
)

// crossingZero finds the moment within [from, from+span] days where the body
// passes 0° prograde, by bisection on the signed distance to 0°.
func crossingZero(t *testing.T, b Body, from, span, step float64) Instant {
	t.Helper()
	var eng Engine
	lon := func(jd float64) float64 {
		l, err := eng.Longitude(b, FromJDTT(jd))
		if err != nil {
			t.Fatal(err)
		}
		return SignedDelta(0, l)
	}
	for jd := from; jd < from+span; jd += step {
		a, c := lon(jd), lon(jd+step)
		if a < 0 && c >= 0 && c-a < 90 {
			lo, hi := jd, jd+step
			for hi-lo > 1e-9 {
				m := (lo + hi) / 2
				if lon(m) < 0 {
					lo = m
				} else {
					hi = m
				}
			}
			return FromJDTT(hi)
		}
	}
	t.Fatalf("%s does not cross 0° in the window", b)
	return Instant{}
}

func TestWrapAtZeroDegrees(t *testing.T) {
	tests := []struct {
		body       Body
		from, span float64
		step       float64
		minSpeed   float64
		maxSpeed   float64
	}{
		{body: Sun, from: 2460385, span: 10, step: 0.5, minSpeed: 0.95, maxSpeed: 1.05}, // March 2024 equinox
		{body: Moon, from: 2460385, span: 30, step: 0.1, minSpeed: 11, maxSpeed: 15.5},  // a 2024 lunar crossing
		{body: Mars, from: 2415020, span: 1200, step: 1, minSpeed: 0.3, maxSpeed: 0.85}, // first prograde crossing after 1900
	}
	var eng Engine
	for _, tt := range tests {
		t.Run(tt.body.String(), func(t *testing.T) {
			at := crossingZero(t, tt.body, tt.from, tt.span, tt.step)
			for _, offset := range []float64{-1e-6, 0, 1e-6} {
				p, err := eng.Position(tt.body, at.AddDays(offset))
				if err != nil {
					t.Fatal(err)
				}
				if p.Lon < 0 || p.Lon >= 360 {
					t.Errorf("offset %g: longitude %v outside [0, 360)", offset, p.Lon)
				}
				if p.Speed < tt.minSpeed || p.Speed > tt.maxSpeed {
					t.Errorf("offset %g: speed %v°/day outside [%v, %v]", offset, p.Speed, tt.minSpeed, tt.maxSpeed)
				}
			}
		})
	}
}

// TestSpeedNearStationIsStable checks that the central difference does not
// depend on the step near a station, where the speed passes through zero.
func TestSpeedNearStationIsStable(t *testing.T) {
	// Library stations taken from testdata/horizons/epochs.csv.
	stations := map[Body]float64{Mercury: 0, Venus: 0, Mars: 0, Pluto: 0}
	for _, e := range loadEpochsByBody(t, "station") {
		if _, ok := stations[e.body]; ok && stations[e.body] == 0 {
			stations[e.body] = e.jd
		}
	}
	for b, jd := range stations {
		t.Run(b.String(), func(t *testing.T) {
			for _, offset := range []float64{-0.5, -0.05, 0, 0.05, 0.5} {
				at := FromJDTT(jd + offset)
				coarse, err := Engine{}.Position(b, at)
				if err != nil {
					t.Fatal(err)
				}
				fine, err := Engine{SpeedStep: 0.001}.Position(b, at)
				if err != nil {
					t.Fatal(err)
				}
				if d := math.Abs(coarse.Speed - fine.Speed); d > 1e-6 {
					t.Errorf("offset %g d: speed depends on step: %.3e vs %.3e", offset, coarse.Speed, fine.Speed)
				}
			}
			before, _ := Engine{}.Position(b, FromJDTT(jd-0.5))
			after, _ := Engine{}.Position(b, FromJDTT(jd+0.5))
			if (before.Speed < 0) == (after.Speed < 0) {
				t.Errorf("speed does not change sign across the station: %.3e → %.3e", before.Speed, after.Speed)
			}
		})
	}
}

type bodyEpoch struct {
	body Body
	jd   float64
}

func loadEpochsByBody(t *testing.T, category string) []bodyEpoch {
	t.Helper()
	names := map[string]Body{}
	for _, b := range Bodies {
		names[b.String()] = b
	}
	var out []bodyEpoch
	for _, r := range readCSV(t, "epochs.csv") {
		if r[1] == category {
			out = append(out, bodyEpoch{body: names[r[2]], jd: num(t, r[3])})
		}
	}
	return out
}

func TestRoundLon(t *testing.T) {
	tests := []struct{ in, want float64 }{
		{in: 0, want: 0},
		{in: 359.99996, want: 0},
		{in: 359.99994, want: 359.9999},
		{in: 123.45675, want: 123.4568},
		{in: -0.00001, want: 0},
	}
	for _, tt := range tests {
		if got := RoundLon(tt.in); got != tt.want {
			t.Errorf("RoundLon(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestUnknownBody(t *testing.T) {
	if _, err := (Engine{}).Longitude(Body(42), FromJDTT(j2000JD)); !errors.Is(err, ErrUnknownBody) {
		t.Fatalf("err = %v, want ErrUnknownBody", err)
	}
}

func TestFromUTCMatchesJD(t *testing.T) {
	at := FromUTC(time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC))
	if math.Abs(at.JDUT()-j2000JD) > 1e-9 {
		t.Fatalf("JDUT = %.9f, want %.1f", at.JDUT(), j2000JD)
	}
	if dt := (at.JDTT() - at.JDUT()) * 86400; dt < 63 || dt > 65 {
		t.Fatalf("ΔT at J2000 = %.2f s, want ≈ 63.8 s", dt)
	}
}

func sampleInstants(n int) []Instant {
	out := make([]Instant, n)
	for i := range out {
		out[i] = FromJDTT(2415020.5 + float64(i)*(2462867.5-2415020.5)/float64(n-1))
	}
	return out
}

// TestConcurrentDeterminism runs the engine from many goroutines, starting
// from a cold Pluto cache, and requires bit-identical results to a
// sequential run. Run with -race.
func TestConcurrentDeterminism(t *testing.T) {
	instants := sampleInstants(64)
	var eng Engine
	astronomy.Reset()
	want := make([][10]Position, len(instants))
	for i, at := range instants {
		p, err := eng.Positions(at)
		if err != nil {
			t.Fatal(err)
		}
		want[i] = p
	}

	astronomy.Reset()
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := range workers {
		wg.Go(func() {
			for k := range instants {
				i := (k*7 + w*13) % len(instants)
				got, err := eng.Positions(instants[i])
				if err != nil {
					errs <- err
					return
				}
				if got != want[i] {
					errs <- errors.New("concurrent result differs from sequential result")
					return
				}
				_ = SiderealTime(instants[i])
				_ = TrueObliquity(instants[i])
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// TestDumpForArchComparison writes full-precision results to the file named
// by ASTRO01_DUMP so that runs on different architectures can be diffed.
func TestDumpForArchComparison(t *testing.T) {
	path := os.Getenv("ASTRO01_DUMP")
	if path == "" {
		t.Skip("set ASTRO01_DUMP to write a result dump")
	}
	type row struct {
		JDTT      float64      `json:"jd_tt"`
		Positions [10]Position `json:"positions"`
		GAST      float64      `json:"gast"`
		Obliquity float64      `json:"true_obliquity"`
	}
	var eng Engine
	var rows []row
	for _, at := range sampleInstants(500) {
		p, err := eng.Positions(at)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row{JDTT: at.JDTT(), Positions: p, GAST: SiderealTime(at), Obliquity: TrueObliquity(at)})
	}
	b, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
