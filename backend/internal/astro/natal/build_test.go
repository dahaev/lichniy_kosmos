package natal

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2000, time.March, 1, 12, 0, 0, 0, time.UTC)

// motion is a body's synthetic longitude as a function of days from t0.
type motion func(d float64) float64

func linear(lon0, speed float64) motion { return func(d float64) float64 { return lon0 + speed*d } }

// station: the body stands still at days ds at longitude lon; a > 0 is a
// station turning direct (minimum), a < 0 turning retrograde (maximum).
func station(lon, ds, a float64) motion {
	return func(d float64) float64 { return lon + a*(d-ds)*(d-ds) }
}

// fakeEphemeris is an analytic Ephemeris for edge cases; speeds are exact
// derivatives by a small symmetric difference.
type fakeEphemeris struct {
	m   [BodyCount]motion
	sky Sky
	err error
}

func newFake() *fakeEphemeris {
	f := &fakeEphemeris{sky: Sky{SiderealTime: 100, Obliquity: 23.44}}
	// Defaults far from boundaries and from each other's aspects.
	for i, b := range Bodies {
		f.m[b] = linear(13+float64(i)*35.5, 0.5+float64(i)*0.01)
	}
	f.m[Sun] = linear(15, 0.9856)
	f.m[Moon] = linear(47, 13.2)
	return f
}

func (f *fakeEphemeris) Position(b Body, t time.Time) (Position, error) {
	if f.err != nil {
		return Position{}, f.err
	}
	d := t.Sub(t0).Hours() / 24
	const h = 1e-5
	return Position{
		Longitude: Normalize(f.m[b](d)),
		Speed:     (f.m[b](d+h) - f.m[b](d-h)) / (2 * h),
	}, nil
}

func (f *fakeEphemeris) Sky(time.Time) (Sky, error) { return f.sky, f.err }

func build(t *testing.T, f *fakeEphemeris, in Input) Chart {
	t.Helper()
	c, err := Build(context.Background(), f, in)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func known(at time.Time) Input {
	return Input{Mode: Known, Moment: at, Latitude: 55.75, Longitude: 37.62}
}

func hasWarning(c Chart, code WarningCode, b Body) bool {
	return slices.Contains(c.Warnings, Warning{Code: code, Body: b})
}

func findAspect(c Chart, a, b Body) (Aspect, bool) {
	for _, x := range c.Aspects {
		if x.A == a && x.B == b {
			return x, true
		}
	}
	return Aspect{}, false
}

func TestKnownSignBoundaryAndRetrograde(t *testing.T) {
	f := newFake()
	f.m[Mars] = linear(29.99996, -0.3) // rounds to 30.0000 → Taurus; retrograde
	f.m[Venus] = linear(359.99996, 1.2)
	f.m[Jupiter] = station(200, 0, 0.001) // speed exactly 0 → direct
	f.m[Moon] = linear(100, -13)          // luminaries are never retrograde
	c := build(t, f, known(t0))

	mars := c.Bodies[Mars]
	if mars.Retrograde != RetrogradeMotion || !hasWarning(c, WarnSignBoundary, Mars) {
		t.Errorf("mars: %+v, warnings %v", mars, c.Warnings)
	}
	if APISign(mars.Longitude) != 1 || !slices.Equal(mars.PossibleSigns, []Sign{1}) {
		t.Errorf("mars published sign %s, possible %v", APISign(mars.Longitude), mars.PossibleSigns)
	}
	if c.Bodies[Jupiter].Retrograde != Direct || c.Bodies[Moon].Retrograde != Direct {
		t.Error("zero speed or a luminary reported as retrograde")
	}
	if !hasWarning(c, WarnSignBoundary, Venus) || hasWarning(c, WarnSignBoundary, Saturn) {
		t.Errorf("warnings %v", c.Warnings)
	}
	var out struct {
		Bodies []struct {
			ID                 string   `json:"id"`
			ReferenceLongitude float64  `json:"reference_longitude"`
			Sign               string   `json:"sign"`
			PossibleSigns      []string `json:"possible_signs"`
			Retrograde         *bool    `json:"retrograde"`
		} `json:"bodies"`
	}
	mustRoundTrip(t, c, &out)
	if v := out.Bodies[Venus]; v.ReferenceLongitude != 0 || v.Sign != "aries" {
		t.Errorf("venus at 359.99996 published as %v %s", v.ReferenceLongitude, v.Sign)
	}
	if m := out.Bodies[Mars]; m.ReferenceLongitude != 30 || m.Sign != "taurus" || m.Retrograde == nil || !*m.Retrograde {
		t.Errorf("mars published as %+v", m)
	}
}

func TestKnownOrbBoundaryInclusive(t *testing.T) {
	f := newFake()
	f.m[Sun] = linear(100, 1)
	f.m[Mercury] = linear(108, 1)         // conjunction, orb exactly 8
	f.m[Venus] = linear(100+60+4, 1)      // sextile at 4 (exact boundary)
	f.m[Mars] = linear(100+90+6.0001, 1)  // square just outside
	f.m[Jupiter] = linear(100-180+0.5, 1) // opposition across 0°/360°
	c := build(t, f, known(t0))

	if a, ok := findAspect(c, Sun, Mercury); !ok || a.Kind != Conjunction || math.Abs(a.Orb-8) > 1e-9 {
		t.Errorf("sun–mercury: %+v %v", a, ok)
	}
	if a, ok := findAspect(c, Sun, Venus); !ok || a.Kind != Sextile {
		t.Errorf("sun–venus: %+v %v", a, ok)
	}
	if a, ok := findAspect(c, Sun, Mars); ok {
		t.Errorf("sun–mars outside the orb: %+v", a)
	}
	if a, ok := findAspect(c, Sun, Jupiter); !ok || a.Kind != Opposition || math.Abs(a.Orb-0.5) > 1e-9 {
		t.Errorf("sun–jupiter: %+v %v", a, ok)
	}
	var out struct {
		Aspects []struct {
			A, B, Kind string
			OrbDeg     *float64 `json:"orb_deg"`
		} `json:"aspects"`
	}
	mustRoundTrip(t, c, &out)
	for _, a := range out.Aspects {
		if a.OrbDeg == nil || *a.OrbDeg != math.Round(*a.OrbDeg*100)/100 {
			t.Errorf("aspect %+v: orb missing or not rounded to 0.01", a)
		}
	}
}

func TestRangeAcrossZeroAndSigns(t *testing.T) {
	f := newFake()
	f.m[Moon] = linear(359.9, 13.2) // ±60 min: ±0.55°, crosses 0°
	c := build(t, f, Input{Mode: Range, Moment: t0, Uncertainty: time.Hour})
	moon := c.Bodies[Moon]
	r := moon.Span.rounded()
	if r.From <= r.To || !r.Contains(RoundLongitude(moon.Longitude)) {
		t.Errorf("moon range %+v must cross 0° and contain %v", r, moon.Longitude)
	}
	if want := 13.2 * 2.0 / 24; math.Abs(moon.Span.Max-moon.Span.Min-want) > 1e-6 {
		t.Errorf("moon span width %v, want %v", moon.Span.Max-moon.Span.Min, want)
	}
	if !slices.Equal(moon.PossibleSigns, []Sign{11, 0}) || !hasWarning(c, WarnSignBoundary, Moon) {
		t.Errorf("moon possible signs %v, warnings %v", moon.PossibleSigns, c.Warnings)
	}
	if c.Bodies[Sun].Retrograde != Direct || c.Houses != nil || c.Angles != nil {
		t.Error("range must have no houses or angles; the Sun is direct")
	}
}

func TestRangeMarginAddsNeighbourSign(t *testing.T) {
	f := newFake()
	// Span ends 0.015° before 30°: within the 0.02° margin.
	f.m[Mars] = linear(29.985-0.5*2.0/24, 0.5)
	c := build(t, f, Input{Mode: Range, Moment: t0.Add(time.Hour), Uncertainty: time.Hour})
	if got := c.Bodies[Mars].PossibleSigns; !slices.Equal(got, []Sign{0, 1}) {
		t.Errorf("possible signs %v, want aries+taurus", got)
	}
	f.m[Mars] = linear(29.975-0.5*2.0/24, 0.5) // 0.025° away: one sign
	c = build(t, f, Input{Mode: Range, Moment: t0.Add(time.Hour), Uncertainty: time.Hour})
	if got := c.Bodies[Mars].PossibleSigns; !slices.Equal(got, []Sign{0}) || hasWarning(c, WarnSignBoundary, Mars) {
		t.Errorf("possible signs %v, warnings %v", got, c.Warnings)
	}
}

func TestIntervalStationExtremum(t *testing.T) {
	f := newFake()
	// Mercury turns retrograde 3 h 07 min after the local noon reference,
	// between grid nodes: its longitude maximum is inside the day, above
	// both ends, and only the station search finds it.
	const ds = (3 + 7.0/60) / 24
	f.m[Mercury] = station(150, ds, -0.6)
	utc := time.UTC
	day := Input{Mode: Unknown, Date: Date{2000, time.March, 1}, Location: utc}
	c := build(t, f, day)
	m := c.Bodies[Mercury]
	if m.Retrograde != Undetermined {
		t.Errorf("mercury retrograde %v, want undetermined", m.Retrograde)
	}
	if math.Abs(m.Span.Max-150) > 1e-9 {
		t.Errorf("span max %.12f, want the station longitude 150", m.Span.Max)
	}
	if want := 150 - 0.6*(0.5+ds)*(0.5+ds); math.Abs(m.Span.Min-want) > 1e-9 {
		t.Errorf("span min %.12f, want %.12f", m.Span.Min, want)
	}
	var out struct {
		Bodies []struct {
			Retrograde *bool `json:"retrograde"`
		} `json:"bodies"`
	}
	mustRoundTrip(t, c, &out)
	if out.Bodies[Mercury].Retrograde != nil {
		t.Error("undetermined retrograde must serialize as null")
	}

	// A body close to, but not at, a station: speed below ε_v.
	f.m[Mercury] = station(150, 2, -0.0004) // |v| ≤ 2·0.0004·2.5 = 0.002
	if c := build(t, f, day); c.Bodies[Mercury].Retrograde != Undetermined {
		t.Errorf("slow body: retrograde %v, want undetermined", c.Bodies[Mercury].Retrograde)
	}
	f.m[Mercury] = linear(150, -0.8) // clearly retrograde all day
	if c := build(t, f, day); c.Bodies[Mercury].Retrograde != RetrogradeMotion {
		t.Errorf("retrograde body: %v", c.Bodies[Mercury].Retrograde)
	}
}

func TestStableAspects(t *testing.T) {
	f := newFake()
	day := Input{Mode: Unknown, Date: Date{2000, time.March, 1}, Location: time.UTC}
	// Moon moves 13.2°/day against a slow Saturn: the difference sweeps
	// 13.1° over the day (reference at noon, d ∈ [−0.5, 0.5]).
	f.m[Saturn] = linear(200, 0.1)
	f.m[Moon] = linear(200.05, 13.2) // difference ∈ [−6.5, 6.6]: stable conjunction
	c := build(t, f, day)
	if a, ok := findAspect(c, Moon, Saturn); !ok || a.Kind != Conjunction {
		t.Errorf("moon–saturn within ±8° all day: %+v %v", a, ok)
	}
	f.m[Moon] = linear(204.55, 13.2) // difference ∈ [−2, 11.1]: leaves the orb
	c = build(t, f, day)
	if a, ok := findAspect(c, Moon, Saturn); ok {
		t.Errorf("moon–saturn leaves the orb and cannot be stable: %+v", a)
	}

	// Two slow planets, 118°–122° apart all day: a stable trine without orb.
	f.m[Jupiter] = linear(10, 0.1)
	f.m[Neptune] = linear(130, 0.05)
	c = build(t, f, day)
	if a, ok := findAspect(c, Jupiter, Neptune); !ok || a.Kind != Trine || a.Orb != 0 {
		t.Errorf("jupiter–neptune: %+v %v", a, ok)
	}

	// Relative station: the separation peaks between grid nodes (14:31) at
	// 8.000001°, while every node stays inside the orb. Only the extremum
	// search catches it.
	f.m[Mars] = linear(50, 0.7)
	const dp = (2 + 31.0/60) / 24
	f.m[Venus] = func(d float64) float64 { return 50 + 0.7*d + 8.000001 - 4*(d-dp)*(d-dp) }
	c = build(t, f, day)
	if a, ok := findAspect(c, Venus, Mars); ok {
		t.Errorf("venus–mars exceeds the orb at the extremum: %+v", a)
	}
	var out struct {
		Aspects []map[string]any `json:"aspects"`
	}
	mustRoundTrip(t, c, &out)
	for _, a := range out.Aspects {
		if _, ok := a["orb_deg"]; ok {
			t.Errorf("unknown aspect has orb_deg: %v", a)
		}
	}
}

func TestKnownHousesAndPolar(t *testing.T) {
	f := newFake()
	c := build(t, f, known(t0))
	if len(c.Houses) != 12 || c.Angles == nil || hasWarning(c, WarnHousesUnavailable, NoBody) {
		t.Fatalf("moscow: houses %v angles %v", c.Houses, c.Angles)
	}
	if math.Abs(Wrap(c.Houses[0]-c.Angles.ASC)) > 1e-12 || math.Abs(Wrap(c.Houses[9]-c.Angles.MC)) > 1e-12 {
		t.Error("cusps 1/10 differ from ASC/MC")
	}
	in := known(t0)
	in.Latitude = 69.35 // Norilsk
	c = build(t, f, in)
	if c.Houses != nil || c.Angles != nil || !hasWarning(c, WarnHousesUnavailable, NoBody) {
		t.Errorf("norilsk: houses %v angles %v warnings %v", c.Houses, c.Angles, c.Warnings)
	}
	var out map[string]any
	mustRoundTrip(t, c, &out)
	if _, ok := out["houses"]; ok {
		t.Error("houses serialized for a polar chart")
	}
	if _, ok := out["angles"]; ok {
		t.Error("angles serialized for a polar chart")
	}
}

func TestErrorsPropagate(t *testing.T) {
	f := newFake()
	f.err = errors.New("engine down")
	for _, in := range []Input{known(t0), {Mode: Range, Moment: t0, Uncertainty: 15 * time.Minute}} {
		if _, err := Build(context.Background(), f, in); !errors.Is(err, f.err) {
			t.Errorf("%s: got %v", in.Mode, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Build(ctx, newFake(), Input{Mode: Unknown, Date: Date{2000, 3, 1}, Location: time.UTC}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: %v", err)
	}
}

func TestNonFiniteEphemerisIsRejected(t *testing.T) {
	f := newFake()
	f.m[Pluto] = func(float64) float64 { return math.NaN() }
	if _, err := Build(context.Background(), f, known(t0)); !errors.Is(err, ErrNumerical) {
		t.Errorf("got %v, want ErrNumerical", err)
	}
}

func mustRoundTrip(t *testing.T, c Chart, v any) {
	t.Helper()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}
