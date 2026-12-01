// Package houses computes the chart angles (ASC, MC, DSC, IC) and Placidus
// house cusps from the local sidereal time, the true obliquity of the
// ecliptic and the geographic latitude. Pure functions; rules — ARCH §12.1,
// §12.5 Q4-c.
package houses

import (
	"errors"
	"math"
)

// Angles are the four chart angles, ecliptic longitudes in degrees [0, 360).
type Angles struct {
	ASC, MC, DSC, IC float64
}

var (
	// ErrPolar: the place lies on or beyond the polar circle
	// (|φ| ≥ 90° − ε). Neither angles nor Placidus houses are published
	// there (Q4-c).
	ErrPolar = errors.New("houses: place on or beyond the polar circle")
	// ErrDegenerate: the input or the result is not a valid configuration
	// (non-finite values, degenerate ascendant, broken cusp order).
	ErrDegenerate = errors.New("houses: degenerate configuration")
	// ErrNoConvergence: the Placidus iteration did not converge.
	ErrNoConvergence = errors.New("houses: Placidus iteration did not converge")
)

const (
	maxIterations = 50   // Q4-c
	convergeDeg   = 1e-9 // Q4-c: iteration tolerance, degrees of right ascension
	checkDeg      = 1e-6 // Q4-c: cusp 1 = ASC, cusp 10 = MC tolerance
)

const deg = math.Pi / 180

// ComputeAngles returns ASC, MC, DSC and IC. ramc is the right ascension of
// the meridian (local apparent sidereal time) and eps the true obliquity, in
// degrees; lat is the geographic latitude, north positive.
func ComputeAngles(ramc, eps, lat float64) (Angles, error) {
	if err := checkInput(ramc, eps, lat); err != nil {
		return Angles{}, err
	}
	sr, cr := math.Sincos(ramc * deg)
	se, ce := math.Sincos(eps * deg)
	mc := normalize(math.Atan2(sr, cr*ce) / deg)
	// Eastern intersection of the horizon and the ecliptic. Inside the polar
	// circles numerator and denominator never vanish together.
	y := cr
	x := -(sr*ce + math.Tan(lat*deg)*se)
	if math.Hypot(x, y) < 1e-12 {
		return Angles{}, ErrDegenerate
	}
	asc := normalize(math.Atan2(y, x) / deg)
	a := Angles{ASC: asc, MC: mc, DSC: normalize(asc + 180), IC: normalize(mc + 180)}
	if !finite(a.ASC, a.MC, a.DSC, a.IC) {
		return Angles{}, ErrDegenerate
	}
	return a, nil
}

// Placidus returns the twelve house cusps, index 0 = house 1. Cusp 1 is the
// ASC and cusp 10 the MC; cusps 11, 12, 2, 3 trisect the diurnal and
// nocturnal semi-arcs; cusps 4–9 are opposite to 10–3.
func Placidus(ramc, eps, lat float64) ([12]float64, error) {
	var c [12]float64
	a, err := ComputeAngles(ramc, eps, lat)
	if err != nil {
		return c, err
	}
	// Positions along the eastern half of the sky in semi-arc units, from
	// the MC (0) through the ASC (1) to the IC (2).
	var east [5]float64 // cusps 11, 12, 1, 2, 3
	for i, p := range [5]float64{1.0 / 3, 2.0 / 3, 1, 4.0 / 3, 5.0 / 3} {
		if east[i], err = semiArcCusp(ramc, eps, lat, p); err != nil {
			return c, err
		}
	}
	// The semi-arc iteration at p = 1 must land on the ASC of the closed
	// formula; cusp 10 is the MC by construction (H = 0).
	if math.Abs(wrap(east[2]-a.ASC)) > checkDeg {
		return c, ErrDegenerate
	}
	c[0], c[1], c[2] = a.ASC, east[3], east[4]
	c[9], c[10], c[11] = a.MC, east[0], east[1]
	for i := 3; i < 9; i++ {
		c[i] = normalize(c[(i+6)%12] + 180)
	}
	if !finite(c[:]...) {
		return c, ErrDegenerate
	}
	// Cusps follow each other counterclockwise, each step under 180°.
	for i := range c {
		step := normalize(c[(i+1)%12] - c[i])
		if step <= 0 || step >= 180 {
			return c, ErrDegenerate
		}
	}
	return c, nil
}

// semiArcCusp finds the ecliptic point whose right ascension is
// RAMC + H(p), where H = p·DSA for p ≤ 1 and DSA + (p−1)·NSA beyond the
// horizon (DSA, NSA — diurnal and nocturnal semi-arcs of the point itself).
//
// The classic fixed-point iteration RA ← RAMC + H(RA) diverges already at
// moderate latitudes (|dH/dRA| > 1), so the root of f(RA) = RAMC + H(RA) − RA
// is bracketed instead: H ∈ (0°, 180°) gives f(RAMC) > 0 and
// f(RAMC + 180°) < 0. Bisection reaches 10⁻⁹° in 38 halvings (≤ 50, Q4-c).
func semiArcCusp(ramc, eps, lat, p float64) (float64, error) {
	se, ce := math.Sincos(eps * deg)
	tl := math.Tan(lat * deg)
	f := func(ra float64) (float64, bool) {
		sr, cr := math.Sincos(ra * deg)
		dec := math.Asin(se * math.Sin(math.Atan2(sr, cr*ce)))
		x := -tl * math.Tan(dec)
		if !(x >= -1 && x <= 1) {
			return 0, false // circumpolar point: no semi-arc
		}
		dsa := math.Acos(x) / deg
		h := p * dsa
		if p > 1 {
			h = dsa + (p-1)*(180-dsa)
		}
		return ramc + h - ra, true
	}
	lo, hi := ramc, ramc+180
	for range maxIterations {
		mid := (lo + hi) / 2
		v, ok := f(mid)
		if !ok {
			return 0, ErrDegenerate
		}
		if v > 0 {
			lo = mid
		} else {
			hi = mid
		}
		if hi-lo < convergeDeg {
			ra := (lo + hi) / 2
			sr, cr := math.Sincos(ra * deg)
			return normalize(math.Atan2(sr, cr*ce) / deg), nil
		}
	}
	return 0, ErrNoConvergence
}

func checkInput(ramc, eps, lat float64) error {
	if !finite(ramc, eps, lat) || eps <= 0 || eps >= 45 || lat < -90 || lat > 90 {
		return ErrDegenerate
	}
	if math.Abs(lat) >= 90-eps {
		return ErrPolar
	}
	return nil
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func normalize(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	if a >= 360 {
		a = 0
	}
	return a
}

func wrap(d float64) float64 {
	d = math.Mod(d, 360)
	switch {
	case d > 180:
		d -= 360
	case d <= -180:
		d += 360
	}
	return d
}
