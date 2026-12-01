package natal_test

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
)

var update = flag.Bool("update", false, "rewrite testdata/charts golden files")

const chartsDir = "../../../testdata/charts"

// Golden charts: synthetic births (no client data) covering all modes,
// southern and polar places. They serve as regression fixtures and as
// contract-valid samples for frontend mocks (ARCH §23.1, B2).
func goldenInputs(t *testing.T) map[string]natal.Input {
	return map[string]natal.Input{
		"known_moscow_1990":                {Mode: natal.Known, Moment: time.Date(1990, 6, 15, 5, 30, 0, 0, time.UTC), Latitude: 55.7558, Longitude: 37.6173},
		"known_sydney_1975":                {Mode: natal.Known, Moment: time.Date(1975, 1, 20, 22, 10, 0, 0, time.UTC), Latitude: -33.8688, Longitude: 151.2093},
		"known_norilsk_2003":               {Mode: natal.Known, Moment: time.Date(2003, 12, 1, 2, 0, 0, 0, time.UTC), Latitude: 69.3535, Longitude: 88.2027},
		"range60_novosibirsk_1984":         {Mode: natal.Range, Moment: time.Date(1984, 2, 29, 8, 45, 0, 0, time.UTC), Uncertainty: time.Hour},
		"unknown_utc_2024_mercury_station": {Mode: natal.Unknown, Date: natal.Date{Year: 2024, Month: time.April, Day: 1}, Location: time.UTC},
		"unknown_moscow_1966":              {Mode: natal.Unknown, Date: natal.Date{Year: 1966, Month: time.October, Day: 30}, Location: zone(t, "Europe/Moscow")},
		"unknown_new_york_dst_25h_2024":    {Mode: natal.Unknown, Date: natal.Date{Year: 2024, Month: time.November, Day: 3}, Location: zone(t, "America/New_York")},
	}
}

// numTolerance absorbs the last-digit difference of rounding to 0.0001°
// (0.01° for orbs) between architectures (ASTRO-01 §6, §8 п. 7).
const numTolerance = 0.0101

func TestGoldenCharts(t *testing.T) {
	for name, in := range goldenInputs(t) {
		t.Run(name, func(t *testing.T) {
			got, err := json.MarshalIndent(build(t, in), "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(chartsDir, name+".json")
			if *update {
				if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create)", err)
			}
			var g, w any
			if err := json.Unmarshal(got, &g); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(want, &w); err != nil {
				t.Fatal(err)
			}
			if diff := compareJSON("$", g, w); diff != "" {
				t.Errorf("chart differs from %s: %s", path, diff)
			}
		})
	}
}

// compareJSON compares decoded JSON: structure and strings exactly, numbers
// within numTolerance.
func compareJSON(path string, got, want any) string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("%s: got %v, want %v", path, got, want)
		}
		for k, wv := range w {
			if d := compareJSON(path+"."+k, g[k], wv); d != "" {
				return d
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("%s: got %v, want %v", path, got, want)
		}
		for i := range w {
			if d := compareJSON(fmt.Sprintf("%s[%d]", path, i), g[i], w[i]); d != "" {
				return d
			}
		}
	case float64:
		g, ok := got.(float64)
		// 359.9999 and 0 are neighbours on the circle.
		if !ok || math.Abs(natal.Wrap(g-w)) > numTolerance {
			return fmt.Sprintf("%s: got %v, want %v", path, got, want)
		}
	default:
		if got != want {
			return fmt.Sprintf("%s: got %v, want %v", path, got, want)
		}
	}
	return ""
}
