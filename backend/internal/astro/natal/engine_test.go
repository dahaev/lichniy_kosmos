package natal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/ephemeris"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
)

// Tests on the real engine: contract conformance, interval verification by
// brute force, real stations, determinism.

var (
	engOnce sync.Once
	eng     *ephemeris.Engine
	engErr  error
)

func engine(t testing.TB) *ephemeris.Engine {
	t.Helper()
	engOnce.Do(func() { eng, engErr = ephemeris.New() })
	if engErr != nil {
		t.Fatal(engErr)
	}
	return eng
}

func zone(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func build(t testing.TB, in natal.Input) natal.Chart {
	t.Helper()
	c, err := natal.Build(context.Background(), engine(t), in)
	if err != nil {
		t.Fatalf("%+v: %v", in, err)
	}
	return c
}

func chartSchema(t *testing.T) *openapi3.Schema {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return doc.Components.Schemas["Chart"].Value
}

// randomInput draws a birth in 1900–2030 at a random place, in any mode.
func randomInput(t *testing.T, r *rand.Rand) natal.Input {
	zones := []string{"Europe/Moscow", "Asia/Novosibirsk", "America/New_York", "Australia/Sydney", "Pacific/Auckland", "UTC", "Asia/Kolkata", "America/Sao_Paulo"}
	sec := r.Int64N(int64(time.Date(2030, 12, 31, 0, 0, 0, 0, time.UTC).Sub(time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC)) / time.Second))
	m := time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second)
	switch r.IntN(3) {
	case 0:
		return natal.Input{Mode: natal.Known, Moment: m, Latitude: r.Float64()*160 - 80, Longitude: r.Float64()*360 - 180}
	case 1:
		return natal.Input{Mode: natal.Range, Moment: m, Uncertainty: []time.Duration{15, 30, 60}[r.IntN(3)] * time.Minute}
	default:
		y, mo, d := m.Date()
		return natal.Input{Mode: natal.Unknown, Date: natal.Date{Year: y, Month: mo, Day: d}, Location: zone(t, zones[r.IntN(len(zones))])}
	}
}

// contractChart mirrors the published JSON for invariant checks.
type contractChart struct {
	Mode      string `json:"mode"`
	TimeBasis struct {
		ReferenceMoment    string `json:"reference_moment"`
		UncertaintyMinutes *int   `json:"uncertainty_minutes"`
	} `json:"time_basis"`
	Bodies []struct {
		ID                 string   `json:"id"`
		ReferenceLongitude float64  `json:"reference_longitude"`
		Sign               string   `json:"sign"`
		PossibleSigns      []string `json:"possible_signs"`
		Retrograde         *bool    `json:"retrograde"`
		LongitudeRange     *struct {
			From float64 `json:"from"`
			To   float64 `json:"to"`
		} `json:"longitude_range"`
	} `json:"bodies"`
	Aspects []struct {
		A, B, Kind string
		OrbDeg     *float64 `json:"orb_deg"`
	} `json:"aspects"`
	Houses []struct {
		Number    int     `json:"number"`
		Longitude float64 `json:"longitude"`
	} `json:"houses"`
	Angles   *struct{ ASC, MC, DSC, IC float64 } `json:"angles"`
	Warnings []struct{ Code, Body string }       `json:"warnings"`
}

var signIDs = []string{"aries", "taurus", "gemini", "cancer", "leo", "virgo", "libra", "scorpio", "sagittarius", "capricorn", "aquarius", "pisces"}

func onGrid(v float64) bool { return math.Abs(v*1e4-math.Round(v*1e4)) < 1e-6 }

func onArc(from, to, v float64) bool {
	return math.Mod(v-from+360, 360) <= math.Mod(to-from+360, 360)
}

// TestChartsMatchContract builds charts for random inputs in all modes and
// checks them against the OpenAPI schema and the contract invariants.
func TestChartsMatchContract(t *testing.T) {
	schema := chartSchema(t)
	r := rand.New(rand.NewPCG(37, 2026))
	n := 150
	if testing.Short() {
		n = 60
	}
	modes := map[string]int{}
	for range n {
		in := randomInput(t, r)
		c := build(t, in)
		raw, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatal(err)
		}
		if err := schema.VisitJSON(generic); err != nil {
			t.Fatalf("%+v: schema violation: %v\n%s", in, err, raw)
		}
		var cc contractChart
		if err := json.Unmarshal(raw, &cc); err != nil {
			t.Fatal(err)
		}
		modes[cc.Mode]++
		checkInvariants(t, in, c, cc)
	}
	t.Logf("charts per mode: %v", modes)
}

func checkInvariants(t *testing.T, in natal.Input, c natal.Chart, cc contractChart) {
	t.Helper()
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%s %v: "+format, append([]any{in.Mode, c.Reference}, args...)...)
	}
	wantRef := map[natal.Mode]string{natal.Known: "birth_moment", natal.Range: "interval_midpoint", natal.Unknown: "local_noon"}[in.Mode]
	if cc.Mode != string(in.Mode) || cc.TimeBasis.ReferenceMoment != wantRef {
		fail("mode %s reference %s", cc.Mode, cc.TimeBasis.ReferenceMoment)
	}
	if (cc.TimeBasis.UncertaintyMinutes != nil) != (in.Mode == natal.Range) {
		fail("uncertainty_minutes presence")
	}
	for i, b := range cc.Bodies {
		sign := signIDs[int(b.ReferenceLongitude/30)]
		if !onGrid(b.ReferenceLongitude) || b.Sign != sign || !slices.Contains(b.PossibleSigns, b.Sign) {
			fail("%s: lon %v sign %s possible %v", b.ID, b.ReferenceLongitude, b.Sign, b.PossibleSigns)
		}
		if (i == 0 || i == 1) && (b.Retrograde == nil || *b.Retrograde) {
			fail("%s is retrograde or undetermined", b.ID)
		}
		switch in.Mode {
		case natal.Known:
			if b.Retrograde == nil || b.LongitudeRange != nil || len(b.PossibleSigns) != 1 {
				fail("%s: known body %+v", b.ID, b)
			}
			if *b.Retrograde != (i > 1 && c.Bodies[i].Speed < 0) {
				fail("%s: retrograde %v with speed %v", b.ID, *b.Retrograde, c.Bodies[i].Speed)
			}
		default:
			lr := b.LongitudeRange
			if lr == nil || !onGrid(lr.From) || !onGrid(lr.To) || !onArc(lr.From, lr.To, b.ReferenceLongitude) {
				fail("%s: range %+v reference %v", b.ID, lr, b.ReferenceLongitude)
				continue
			}
			// Every sign the range touches is possible.
			for k := range 12 {
				if onArc(lr.From, lr.To, float64(k)*30) && !slices.Contains(b.PossibleSigns, signIDs[k]) {
					fail("%s: range %+v crosses into %s, possible %v", b.ID, lr, signIDs[k], b.PossibleSigns)
				}
			}
		}
		warned := slices.ContainsFunc(cc.Warnings, func(w struct{ Code, Body string }) bool {
			return w.Code == "sign_boundary" && w.Body == b.ID
		})
		near := natal.NearSignBoundary(c.Bodies[i].Longitude, natal.SignMargin)
		if in.Mode == natal.Known && warned != near || in.Mode != natal.Known && warned != (len(b.PossibleSigns) > 1) {
			fail("%s: sign_boundary %v, possible %v", b.ID, warned, b.PossibleSigns)
		}
	}
	for _, a := range cc.Aspects {
		if (a.OrbDeg != nil) != (in.Mode == natal.Known) {
			fail("aspect %+v orb presence", a)
		}
	}
	polar := math.Abs(in.Latitude) >= 66.4
	switch {
	case in.Mode != natal.Known:
		if cc.Houses != nil || cc.Angles != nil {
			fail("houses or angles outside known")
		}
	case len(cc.Houses) == 12:
		for i, h := range cc.Houses {
			if h.Number != i+1 || !onGrid(h.Longitude) {
				fail("house %+v", h)
			}
		}
		if cc.Angles == nil || cc.Angles.ASC != cc.Houses[0].Longitude || cc.Angles.MC != cc.Houses[9].Longitude {
			fail("angles %+v vs cusps", cc.Angles)
		}
	default:
		if !polar || cc.Angles != nil || len(cc.Warnings) == 0 || cc.Warnings[0].Code != "houses_unavailable" {
			fail("lat %.2f: houses %v angles %v warnings %v", in.Latitude, cc.Houses, cc.Angles, cc.Warnings)
		}
	}
}

// TestIntervalAgainstBruteForce verifies Q4-b on real motion: one-minute
// sampling of the whole interval must stay inside the computed spans and
// the computed extremes must be attained; every stable aspect must hold at
// every sample, and every rejected pair must leave its orb somewhere (or
// touch the boundary within the bisection resolution).
func TestIntervalAgainstBruteForce(t *testing.T) {
	e := engine(t)
	r := rand.New(rand.NewPCG(4, 2))
	days := []natal.Date{
		{Year: 2024, Month: time.April, Day: 1}, // Mercury station
		{Year: 1990, Month: time.June, Day: 15},
	}
	n := 6
	if testing.Short() {
		n = 2
	}
	for range n {
		y := 1900 + r.IntN(131)
		days = append(days, natal.Date{Year: y, Month: time.Month(1 + r.IntN(12)), Day: 1 + r.IntN(28)})
	}
	const tol = 1e-7 // degrees
	for _, d := range days {
		c := build(t, natal.Input{Mode: natal.Unknown, Date: d, Location: time.UTC})
		start := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
		var lon [natal.BodyCount][]float64 // unwrapped by minute
		for m := 0; m <= 24*60; m++ {
			for _, b := range natal.Bodies {
				p, err := e.Position(b, start.Add(time.Duration(m)*time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				if m == 0 {
					lon[b] = append(lon[b], p.Longitude)
					continue
				}
				prev := lon[b][m-1]
				lon[b] = append(lon[b], prev+natal.Wrap(p.Longitude-prev))
			}
		}
		for _, b := range natal.Bodies {
			sp := c.Bodies[b].Span
			shift := 360 * math.Round((sp.Min-lon[b][0])/360) // align scales
			lo, hi := slices.Min(lon[b])+shift, slices.Max(lon[b])+shift
			if lo < sp.Min-tol || hi > sp.Max+tol {
				t.Errorf("%s %s: brute [%v, %v] escapes span [%v, %v]", d, b, lo, hi, sp.Min, sp.Max)
			}
			// Extremes are attained: one-minute sampling misses at most
			// |v|·30 s, or v′·(30 s)²/2 at a station.
			slack := max(math.Abs(c.Bodies[b].Speed)*30.0/86400, 1e-6)
			if sp.Min < lo-slack || sp.Max > hi+slack {
				t.Errorf("%s %s: span [%v, %v] wider than brute [%v, %v]", d, b, sp.Min, sp.Max, lo, hi)
			}
		}
		for i := range natal.BodyCount {
			for j := i + 1; j < natal.BodyCount; j++ {
				a, b := natal.Bodies[i], natal.Bodies[j]
				stable := slices.IndexFunc(c.Aspects, func(x natal.Aspect) bool { return x.A == a && x.B == b })
				for _, k := range natal.AspectKinds {
					allIn, near := true, false
					for m := range lon[a] {
						dev := math.Abs(natal.Separation(lon[a][m], lon[b][m]) - k.Angle())
						allIn = allIn && dev <= k.Orb()
						near = near || math.Abs(dev-k.Orb()) < 1e-4
					}
					isStable := stable >= 0 && c.Aspects[stable].Kind == k
					if isStable && !allIn {
						t.Errorf("%s %s–%s %s reported stable but leaves the orb", d, a, b, k)
					}
					if !isStable && allIn && !near {
						t.Errorf("%s %s–%s %s holds all day but is not reported", d, a, b, k)
					}
				}
			}
		}
	}
}

// TestRealMercuryStation: Mercury turned retrograde on 2024-04-01 ≈ 22:14
// UTC. A day containing the station has an undetermined direction and a
// span peak inside the day; a known chart there still has a direction.
func TestRealMercuryStation(t *testing.T) {
	c := build(t, natal.Input{Mode: natal.Unknown, Date: natal.Date{Year: 2024, Month: time.April, Day: 1}, Location: time.UTC})
	m := c.Bodies[natal.Mercury]
	if m.Retrograde != natal.Undetermined {
		t.Errorf("mercury on its station day: %v", m.Retrograde)
	}
	e := engine(t)
	start, _ := e.Position(natal.Mercury, time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC))
	end, _ := e.Position(natal.Mercury, time.Date(2024, 4, 2, 0, 0, 0, 0, time.UTC))
	top := m.Span.Max
	if top <= start.Longitude || top <= end.Longitude {
		t.Errorf("span max %v does not exceed the day ends %v, %v", top, start.Longitude, end.Longitude)
	}
	for _, h := range []int{20, 23} {
		k := build(t, natal.Input{Mode: natal.Known, Moment: time.Date(2024, 4, 1, h, 0, 0, 0, time.UTC), Latitude: 55.75, Longitude: 37.62})
		want := natal.Direct
		if h == 23 {
			want = natal.RetrogradeMotion
		}
		if got := k.Bodies[natal.Mercury].Retrograde; got != want {
			t.Errorf("known %02d:00: mercury %v, want %v (speed %v)", h, got, want, k.Bodies[natal.Mercury].Speed)
		}
	}
	// A range far from the station keeps a definite direction.
	rc := build(t, natal.Input{Mode: natal.Range, Moment: time.Date(2024, 4, 10, 12, 0, 0, 0, time.UTC), Uncertainty: time.Hour})
	if rc.Bodies[natal.Mercury].Retrograde != natal.RetrogradeMotion {
		t.Errorf("range on 2024-04-10: mercury %v", rc.Bodies[natal.Mercury].Retrograde)
	}
}

func TestHighLatitudes(t *testing.T) {
	at := time.Date(1995, time.December, 21, 6, 0, 0, 0, time.UTC)
	for _, p := range []struct {
		name     string
		lat, lon float64
		houses   bool
	}{
		{"Saint Petersburg", 59.94, 30.31, true},
		{"Arkhangelsk", 64.54, 40.54, true},
		{"Salekhard (just inside the circle)", 66.53, 66.6, true},
		{"just beyond the circle", 66.57, 66.6, false},
		{"Murmansk", 68.97, 33.08, false},
		{"Norilsk", 69.35, 88.2, false},
		{"Ushuaia", -54.8, -68.3, true},
		{"McMurdo", -77.85, 166.67, false},
	} {
		c := build(t, natal.Input{Mode: natal.Known, Moment: at, Latitude: p.lat, Longitude: p.lon})
		got := c.Houses != nil
		if got != p.houses || (c.Angles != nil) != p.houses {
			t.Errorf("%s: houses %v angles %v, want %v", p.name, got, c.Angles != nil, p.houses)
		}
		warned := slices.Contains(c.Warnings, natal.Warning{Code: natal.WarnHousesUnavailable, Body: natal.NoBody})
		if warned == p.houses {
			t.Errorf("%s: houses_unavailable %v", p.name, warned)
		}
	}
}

// TestDeterministic: identical input gives byte-identical JSON, also under
// concurrent use of one engine.
func TestDeterministic(t *testing.T) {
	inputs := []natal.Input{
		{Mode: natal.Known, Moment: time.Date(1987, 3, 4, 5, 6, 0, 0, time.UTC), Latitude: 55.75, Longitude: 37.62},
		{Mode: natal.Range, Moment: time.Date(2001, 9, 9, 23, 50, 0, 0, time.UTC), Uncertainty: 30 * time.Minute},
		{Mode: natal.Unknown, Date: natal.Date{Year: 1966, Month: 10, Day: 30}, Location: zone(t, "Europe/Moscow")},
	}
	want := make([][]byte, len(inputs))
	for i, in := range inputs {
		b, err := json.Marshal(build(t, in))
		if err != nil {
			t.Fatal(err)
		}
		want[i] = b
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range inputs {
				i := (i + g) % len(inputs)
				c, err := natal.Build(context.Background(), engine(t), inputs[i])
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := json.Marshal(c)
				if !bytes.Equal(b, want[i]) {
					t.Errorf("run %d differs for %s", g, inputs[i].Mode)
				}
			}
		})
	}
	wg.Wait()
}

func benchmarkBuild(b *testing.B, in natal.Input) {
	e := engine(b)
	ctx := context.Background()
	for b.Loop() {
		if _, err := natal.Build(ctx, e, in); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildKnown(b *testing.B) {
	benchmarkBuild(b, natal.Input{Mode: natal.Known, Moment: time.Date(1990, 6, 15, 9, 30, 0, 0, time.UTC), Latitude: 55.75, Longitude: 37.62})
}

func BenchmarkBuildRange60(b *testing.B) {
	benchmarkBuild(b, natal.Input{Mode: natal.Range, Moment: time.Date(1990, 6, 15, 9, 30, 0, 0, time.UTC), Uncertainty: time.Hour})
}

func BenchmarkBuildUnknown(b *testing.B) {
	benchmarkBuild(b, natal.Input{Mode: natal.Unknown, Date: natal.Date{Year: 1990, Month: 6, Day: 15}, Location: zone(b, "Europe/Moscow")})
}

// BenchmarkBuildUnknownStation is the worst case: a 25-hour day with a
// Mercury station inside.
func BenchmarkBuildUnknownStation(b *testing.B) {
	benchmarkBuild(b, natal.Input{Mode: natal.Unknown, Date: natal.Date{Year: 2024, Month: 4, Day: 1}, Location: time.UTC})
}
