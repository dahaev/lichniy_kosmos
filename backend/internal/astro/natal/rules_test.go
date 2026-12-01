package natal

import (
	"math"
	"slices"
	"testing"
)

func TestAPISignUsesRoundedLongitude(t *testing.T) {
	tests := []struct {
		lon  float64
		want Sign
	}{
		{0, 0},
		{29.99994, 0},
		{29.99996, 1}, // rounds to 30.0000
		{30, 1},
		{59.99996, 2},
		{359.99994, 11},
		{359.99996, 0}, // rounds to 360.0000 → 0
		{-0.00001, 0},
		{360, 0},
		{720.5, 0},
	}
	for _, tt := range tests {
		if got := APISign(tt.lon); got != tt.want {
			t.Errorf("APISign(%v) = %s, want %s", tt.lon, got, tt.want)
		}
		if r := RoundLongitude(tt.lon); r < 0 || r >= 360 || SignOf(r) != APISign(tt.lon) {
			t.Errorf("RoundLongitude(%v) = %v inconsistent with APISign", tt.lon, r)
		}
	}
}

func TestNearSignBoundaryInclusive(t *testing.T) {
	tests := []struct {
		lon  float64
		want bool
	}{
		{15, false},
		{29.97, false},
		{29.98, true}, // inclusive
		{29.99996, true},
		{30.02, true},
		{30.0201, false},
		{0.01, true},
		{359.99, true},
		{359.98, true},
		{359.97, false},
	}
	for _, tt := range tests {
		if got := NearSignBoundary(tt.lon, SignMargin); got != tt.want {
			t.Errorf("NearSignBoundary(%v) = %v, want %v", tt.lon, got, tt.want)
		}
	}
}

func TestRoundArcOutward(t *testing.T) {
	tests := []struct {
		name     string
		lo, hi   float64
		from, to float64
		signs    []Sign
		contains []float64
		excludes []float64
	}{
		{"inside one sign", 10.00001, 12.99999, 10.0, 13.0, []Sign{0}, []float64{10, 13}, []float64{9.9999, 13.0001}},
		{"on the grid stays put", 10.0001, 12.0002, 10.0001, 12.0002, []Sign{0}, nil, []float64{10.0000, 12.0003}},
		{"across 0°", 359.5, 360.7, 359.5, 0.7, []Sign{11, 0}, []float64{359.9, 0, 0.5}, []float64{1, 180}},
		{"ends at a boundary", 25.00004, 29.99996, 25.0, 30.0, []Sign{0, 1}, []float64{30}, nil},
		{"negative unwrapped", -0.3, 0.2, 359.7, 0.2, []Sign{11, 0}, []float64{0}, nil},
		{"three signs", 28, 61, 28, 61, []Sign{0, 1, 2}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := roundArcOutward(tt.lo, tt.hi)
			if math.Abs(a.From-tt.from) > 1e-9 || math.Abs(a.To-tt.to) > 1e-9 {
				t.Errorf("got [%v, %v], want [%v, %v]", a.From, a.To, tt.from, tt.to)
			}
			if got := a.Signs(); !slices.Equal(got, tt.signs) {
				t.Errorf("signs %v, want %v", got, tt.signs)
			}
			for _, v := range tt.contains {
				if !a.Contains(v) {
					t.Errorf("does not contain %v", v)
				}
			}
			for _, v := range tt.excludes {
				if a.Contains(v) {
					t.Errorf("contains %v", v)
				}
			}
		})
	}
}

// TestRoundedArcKeepsEveryRoundedPoint: for any point of a span the rounded
// value is on the rounded arc and its API sign is among the arc's signs.
func TestRoundedArcKeepsEveryRoundedPoint(t *testing.T) {
	for lo := -1.0; lo < 361; lo += 0.37 {
		for _, w := range []float64{0, 0.00003, 0.00007, 0.4, 13.1} {
			a := roundArcOutward(lo, lo+w)
			signs := a.Signs()
			for k := 0.0; k <= 1; k += 0.125 {
				v := lo + k*w
				if !a.Contains(RoundLongitude(v)) || !slices.Contains(signs, APISign(v)) {
					t.Fatalf("span [%v, %v]: point %v (rounded %v, %s) escapes %+v %v", lo, lo+w, v, RoundLongitude(v), APISign(v), a, signs)
				}
			}
		}
	}
}

func TestSeparationRange(t *testing.T) {
	tests := []struct {
		lo, hi, smin, smax float64
	}{
		{10, 20, 10, 20},
		{-5, 3, 0, 5},
		{355, 365, 0, 5},
		{170, 185, 170, 180},
		{-185, -170, 170, 180},
		{-20, -10, 10, 20},
		{100, 100, 100, 100},
		{-100, 300, 0, 180},
		{0, 0, 0, 0},
		{180, 180, 180, 180},
	}
	for _, tt := range tests {
		smin, smax := separationRange(tt.lo, tt.hi)
		if math.Abs(smin-tt.smin) > 1e-12 || math.Abs(smax-tt.smax) > 1e-12 {
			t.Errorf("separationRange(%v, %v) = [%v, %v], want [%v, %v]", tt.lo, tt.hi, smin, smax, tt.smin, tt.smax)
		}
	}
}

func TestAspectOrbBoundaries(t *testing.T) {
	tests := []struct {
		smin, smax float64
		want       AspectKind
		ok         bool
	}{
		{8, 8, Conjunction, true}, // inclusive
		{8.0000001, 8.0000001, 0, false},
		{0, 0, Conjunction, true},
		{56, 56, Sextile, true},
		{55.9999999, 55.9999999, 0, false},
		{64, 64, Sextile, true},
		{84, 96, Square, true},
		{83.9999, 90, 0, false},
		{114, 126, Trine, true},
		{126.0001, 126.0001, 0, false},
		{172, 180, Opposition, true},
		{171.9999999, 180, 0, false},
		{5, 9, 0, false}, // crosses the conjunction orb: not stable
		{30, 30, 0, false},
	}
	for _, tt := range tests {
		k, ok := aspectWithin(tt.smin, tt.smax)
		if ok != tt.ok || (ok && k != tt.want) {
			t.Errorf("aspectWithin(%v, %v) = %s, %v; want %s, %v", tt.smin, tt.smax, k, ok, tt.want, tt.ok)
		}
	}
}

func TestIDs(t *testing.T) {
	want := []string{"sun", "moon", "mercury", "venus", "mars", "jupiter", "saturn", "uranus", "neptune", "pluto"}
	for i, b := range Bodies {
		if b.ID() != want[i] || !b.Valid() {
			t.Errorf("body %d: %s", i, b.ID())
		}
	}
	if Body(10).Valid() || NoBody.Valid() {
		t.Error("out-of-range bodies are valid")
	}
	if Sign(11).ID() != "pisces" || Opposition.ID() != "opposition" {
		t.Error("sign or aspect ids")
	}
}
