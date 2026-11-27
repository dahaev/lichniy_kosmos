package astro01

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

const (
	aries    = 0
	taurus   = 1
	gemini   = 2
	pisces   = 11
	aquarius = 10
)

func TestAPISignUsesRoundedLongitude(t *testing.T) {
	tests := []struct {
		lon  float64
		want int
	}{
		{lon: 0, want: aries},
		{lon: 29.99994, want: aries},
		{lon: 29.99996, want: taurus}, // rounds to 30.0000
		{lon: 30, want: taurus},
		{lon: 59.99996, want: gemini},
		{lon: 359.99994, want: pisces},
		{lon: 359.99996, want: aries}, // rounds to 360.0000 → 0
		{lon: -0.00001, want: aries},
		{lon: 360, want: aries},
	}
	for _, tt := range tests {
		got := APISign(tt.lon)
		if got != tt.want {
			t.Errorf("APISign(%v) = %d, want %d", tt.lon, got, tt.want)
		}
		if r := RoundLon(tt.lon); r < 0 || r >= 360 || Sign(r) != got {
			t.Errorf("RoundLon(%v) = %v is inconsistent with APISign %d", tt.lon, r, got)
		}
	}
}

func TestSignBoundaryWarningUsesFullPrecision(t *testing.T) {
	tests := []struct {
		lon  float64
		want bool
	}{
		{lon: 15, want: false},
		{lon: 29.97, want: false},
		{lon: 29.98, want: true}, // inclusive margin
		{lon: 29.99996, want: true},
		{lon: 30.02, want: true},
		{lon: 30.0201, want: false},
		{lon: 0.01, want: true},
		{lon: 359.99, want: true},
		{lon: 359.98, want: true},
		{lon: 359.97, want: false},
	}
	for _, tt := range tests {
		if got := NearSignBoundary(tt.lon, signMargin); got != tt.want {
			t.Errorf("NearSignBoundary(%v) = %v, want %v", tt.lon, got, tt.want)
		}
	}
	// The warning does not depend on rounding: 29.99996 is published as
	// 30.0000 (Taurus) and still carries the warning.
	if APISign(29.99996) != taurus || !NearSignBoundary(29.99996, signMargin) {
		t.Error("rounded sign and full-precision warning must be decided independently")
	}
}

func TestRoundArcOutward(t *testing.T) {
	tests := []struct {
		name      string
		from, to  float64
		want      Arc
		wantSigns []int
	}{
		{name: "on grid stays", from: 10.1234, to: 12.5, want: Arc{From: 10.1234, To: 12.5}, wantSigns: []int{aries}},
		{name: "floors and ceils", from: 10.12345, to: 12.00001, want: Arc{From: 10.1234, To: 12.0001}, wantSigns: []int{aries}},
		{name: "to rounds onto boundary", from: 25, to: 29.99996, want: Arc{From: 25, To: 30}, wantSigns: []int{aries, taurus}},
		{name: "from just above boundary", from: 30.00004, to: 31, want: Arc{From: 30, To: 31}, wantSigns: []int{taurus}},
		{name: "to rounds onto 360", from: 350, to: 359.99996, want: Arc{From: 350, To: 0}, wantSigns: []int{pisces, aries}},
		{name: "wraps through 0", from: 355.5, to: 4.25, want: Arc{From: 355.5, To: 4.25}, wantSigns: []int{pisces, aries}},
		{name: "spans three signs", from: 28, to: 61, want: Arc{From: 28, To: 61}, wantSigns: []int{aries, taurus, gemini}},
		{name: "wraps across Aquarius-Aries", from: 329.9, to: 0.5, want: Arc{From: 329.9, To: 0.5}, wantSigns: []int{aquarius, pisces, aries}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RoundArcOutward(tt.from, tt.to)
			if math.Abs(got.From-tt.want.From) > 1e-9 || math.Abs(got.To-tt.want.To) > 1e-9 {
				t.Fatalf("RoundArcOutward(%v, %v) = %+v, want %+v", tt.from, tt.to, got, tt.want)
			}
			if s := got.Signs(); !slices.Equal(s, tt.wantSigns) {
				t.Errorf("Signs() = %v, want %v", s, tt.wantSigns)
			}
		})
	}
}

// TestRoundedArcInvariants sweeps references around every sign boundary,
// including 0°/360°, and checks the contract invariants after rounding:
// the published range contains the published reference_longitude, the
// published possible signs contain the published sign, and no sign reached
// by the full-precision range is lost.
func TestRoundedArcInvariants(t *testing.T) {
	offsets := []float64{-0.01, -1e-4, -6e-5, -5e-5, -4e-5, -1e-5, 0, 1e-5, 4e-5, 5e-5, 6e-5, 1e-4, 0.01}
	widths := []float64{0, 1e-5, 4e-5, 1e-4, 0.02, 1, 15}
	for k := range 12 {
		boundary := float64(k) * 30
		for _, off := range offsets {
			ref := NormalizeDeg(boundary + off)
			for _, before := range widths {
				for _, after := range widths {
					from, to := NormalizeDeg(ref-before), NormalizeDeg(ref+after)
					arc := RoundArcOutward(from, to)
					name := fmt.Sprintf("ref=%.6f from=%.6f to=%.6f", ref, from, to)
					if arc.From < 0 || arc.From >= 360 || arc.To < 0 || arc.To >= 360 {
						t.Fatalf("%s: endpoints %+v outside [0, 360)", name, arc)
					}
					if !arc.Contains(RoundLon(ref)) {
						t.Fatalf("%s: rounded arc %+v does not contain reference %v", name, arc, RoundLon(ref))
					}
					signs := arc.Signs()
					if !slices.Contains(signs, APISign(ref)) {
						t.Fatalf("%s: possible signs %v miss published sign %d", name, signs, APISign(ref))
					}
					for _, s := range (Arc{From: from, To: to}).Signs() {
						if !slices.Contains(signs, s) {
							t.Fatalf("%s: rounding lost sign %d (have %v)", name, s, signs)
						}
					}
				}
			}
		}
	}
}
