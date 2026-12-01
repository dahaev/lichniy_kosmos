package houses

import (
	"encoding/csv"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
)

// swissTolDeg is the Q4-d п. 2 tolerance against Swiss Ephemeris.
const swissTolDeg = 0.001

func TestPlacidusAgainstSwissEphemeris(t *testing.T) {
	f, err := os.Open("../../../testdata/houses/swisseph_placidus.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var worstCusp, worstAngle float64
	for _, r := range recs[1:] {
		v := make([]float64, len(r))
		for i, s := range r {
			if v[i], err = strconv.ParseFloat(s, 64); err != nil {
				t.Fatal(err)
			}
		}
		ramc, eps, lat := v[0], v[1], v[2]
		cusps, err := Placidus(ramc, eps, lat)
		if err != nil {
			t.Errorf("RAMC %.4f ε %.4f φ %.4f: %v", ramc, eps, lat, err)
			continue
		}
		for i := range 12 {
			worstCusp = max(worstCusp, math.Abs(wrap(cusps[i]-v[3+i])))
		}
		a, err := ComputeAngles(ramc, eps, lat)
		if err != nil {
			t.Fatal(err)
		}
		worstAngle = max(worstAngle, math.Abs(wrap(a.ASC-v[15])), math.Abs(wrap(a.MC-v[16])))
	}
	t.Logf("Swiss Ephemeris Placidus, %d rows: max |Δcusp| %.2e°, max |ΔASC/MC| %.2e°", len(recs)-1, worstCusp, worstAngle)
	if worstCusp > swissTolDeg || worstAngle > swissTolDeg {
		t.Errorf("deviation from Swiss Ephemeris exceeds %.3f°", swissTolDeg)
	}
}

// equatorial converts an ecliptic longitude (latitude 0) to right ascension
// and declination, degrees.
func equatorial(lon, eps float64) (ra, dec float64) {
	sl, cl := math.Sincos(lon * deg)
	se, ce := math.Sincos(eps * deg)
	ra = normalize(math.Atan2(sl*ce, cl) / deg)
	dec = math.Asin(se*sl) / deg
	return ra, dec
}

// TestAnglesByDefinition checks the angles against their definitions, not
// against the formulas used by the implementation (Q4-d п. 1).
func TestAnglesByDefinition(t *testing.T) {
	const eps = 23.4392911
	for lat := -66.0; lat <= 66.0; lat += 3 {
		for ramc := 0.0; ramc < 360; ramc += 7 {
			a, err := ComputeAngles(ramc, eps, lat)
			if err != nil {
				t.Fatalf("φ %v RAMC %v: %v", lat, ramc, err)
			}
			// ASC: altitude 0 and on the eastern half (hour angle < 0).
			ra, dec := equatorial(a.ASC, eps)
			h := wrap(ramc - ra)
			alt := math.Asin(math.Sin(lat*deg)*math.Sin(dec*deg)+
				math.Cos(lat*deg)*math.Cos(dec*deg)*math.Cos(h*deg)) / deg
			if math.Abs(alt) > 1e-9 || h >= 0 {
				t.Errorf("φ %v RAMC %v: ASC %.6f has altitude %.2e°, hour angle %.4f°", lat, ramc, a.ASC, alt, h)
			}
			// MC: upper culmination, hour angle 0.
			ra, _ = equatorial(a.MC, eps)
			if d := math.Abs(wrap(ramc - ra)); d > 1e-9 {
				t.Errorf("φ %v RAMC %v: MC hour angle %.2e°", lat, ramc, d)
			}
			if math.Abs(wrap(a.DSC-a.ASC-180)) > 1e-12 || math.Abs(wrap(a.IC-a.MC-180)) > 1e-12 {
				t.Errorf("φ %v RAMC %v: DSC/IC are not opposite to ASC/MC", lat, ramc)
			}
		}
	}
}

// TestPlacidusTrisectsSemiArcs checks that cusps 11, 12, 2, 3 sit at 1/3 and
// 2/3 of their own diurnal and nocturnal semi-arcs, and the geometric
// invariants of the cusp circle.
func TestPlacidusTrisectsSemiArcs(t *testing.T) {
	const eps = 23.4392911
	for lat := -66.0; lat <= 66.0; lat += 6 {
		for ramc := 0.5; ramc < 360; ramc += 11 {
			c, err := Placidus(ramc, eps, lat)
			if err != nil {
				t.Fatalf("φ %v RAMC %v: %v", lat, ramc, err)
			}
			check := func(cusp int, frac float64, nocturnal bool) {
				ra, dec := equatorial(c[cusp-1], eps)
				dsa := math.Acos(-math.Tan(lat*deg)*math.Tan(dec*deg)) / deg
				// Eastern hour distance from the upper meridian.
				hEast := normalize(ra - ramc)
				want := frac * dsa
				if nocturnal {
					hEast = normalize(ramc + 180 - ra) // from the lower meridian
					want = frac * (180 - dsa)
				}
				if d := math.Abs(hEast - want); d > 1e-7 {
					t.Errorf("φ %v RAMC %v: cusp %d off its semi-arc fraction by %.2e°", lat, ramc, cusp, d)
				}
			}
			check(11, 1.0/3, false)
			check(12, 2.0/3, false)
			check(2, 2.0/3, true)
			check(3, 1.0/3, true)

			a, _ := ComputeAngles(ramc, eps, lat)
			if c[0] != a.ASC || c[9] != a.MC || c[3] != a.IC || c[6] != a.DSC {
				t.Errorf("φ %v RAMC %v: cusps 1/4/7/10 differ from the angles", lat, ramc)
			}
			for i := range 12 {
				if math.Abs(wrap(c[(i+6)%12]-c[i]-180)) > 1e-12 {
					t.Errorf("φ %v RAMC %v: cusp %d is not opposite to %d", lat, ramc, i+7, i+1)
				}
				if c[i] < 0 || c[i] >= 360 {
					t.Errorf("cusp %d = %v outside [0, 360)", i+1, c[i])
				}
				if s := normalize(c[(i+1)%12] - c[i]); s <= 0 || s >= 180 {
					t.Errorf("φ %v RAMC %v: cusp %d → %d step %.4f° breaks the order", lat, ramc, i+1, (i+1)%12+1, s)
				}
			}
		}
	}
}

func TestEquatorHousesAreSymmetric(t *testing.T) {
	// At φ = 0 and RAMC = 0 the MC is 0° Aries and the ASC 0° Cancer.
	a, err := ComputeAngles(0, 23.44, 0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(a.MC) > 1e-12 || math.Abs(a.ASC-90) > 1e-12 {
		t.Errorf("got MC %v ASC %v, want 0 and 90", a.MC, a.ASC)
	}
}

func TestPolarAndInvalid(t *testing.T) {
	const eps = 23.44
	tests := []struct {
		name         string
		ramc, eps, φ float64
		want         error
	}{
		{"polar circle north (inclusive)", 10, eps, 90 - eps, ErrPolar},
		{"Norilsk", 10, eps, 69.3, ErrPolar},
		{"Murmansk", 200, eps, 68.97, ErrPolar},
		{"south pole", 10, eps, -90, ErrPolar},
		{"latitude NaN", 10, eps, math.NaN(), ErrDegenerate},
		{"RAMC Inf", math.Inf(1), eps, 10, ErrDegenerate},
		{"latitude out of range", 10, eps, 91, ErrDegenerate},
		{"obliquity zero", 10, 0, 10, ErrDegenerate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ComputeAngles(tt.ramc, tt.eps, tt.φ); !errors.Is(err, tt.want) {
				t.Errorf("ComputeAngles: got %v, want %v", err, tt.want)
			}
			if _, err := Placidus(tt.ramc, tt.eps, tt.φ); !errors.Is(err, tt.want) {
				t.Errorf("Placidus: got %v, want %v", err, tt.want)
			}
		})
	}
	// Just inside the polar circle houses still exist.
	if _, err := Placidus(123, eps, 90-eps-0.01); err != nil {
		t.Errorf("φ just inside the polar circle: %v", err)
	}
}

func BenchmarkPlacidus(b *testing.B) {
	for i := 0; b.Loop(); i++ {
		if _, err := Placidus(float64(i%360), 23.44, 55.75); err != nil {
			b.Fatal(err)
		}
	}
}
