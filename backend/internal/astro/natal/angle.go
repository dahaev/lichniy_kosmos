package natal

import "math"

// Normalize maps any finite angle in degrees to [0, 360).
func Normalize(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	if a >= 360 { // -tiny + 360 rounds to 360
		a = 0
	}
	return a
}

// Wrap maps an angle difference in degrees to (-180, 180].
func Wrap(d float64) float64 {
	d = math.Mod(d, 360)
	switch {
	case d > 180:
		d -= 360
	case d <= -180:
		d += 360
	}
	return d
}

// Separation is the angular distance between two longitudes, [0, 180].
func Separation(a, b float64) float64 { return math.Abs(Wrap(a - b)) }

// lonScale is the API precision of longitudes: 0.0001° (ASTRO-01 §8 п. 3).
const lonScale = 1e4

// gridEps absorbs binary representation error when a value already lies on
// the 0.0001° grid, so that outward rounding does not widen it by a step.
const gridEps = 1e-6

// RoundLongitude rounds a longitude to 0.0001° and keeps it in [0, 360):
// 359.99996 becomes 0.
func RoundLongitude(lon float64) float64 {
	return Normalize(math.Round(Normalize(lon)*lonScale) / lonScale)
}

// APISign is the published sign: the sign of the rounded longitude, so it
// always agrees with the published reference_longitude.
func APISign(lon float64) Sign { return SignOf(RoundLongitude(lon)) }

// NearSignBoundary reports whether the full-precision longitude lies within
// margin degrees (inclusive) of a sign boundary.
func NearSignBoundary(lon, margin float64) bool {
	lon = Normalize(lon)
	nearest := math.Round(lon/30) * 30
	return math.Abs(lon-nearest) <= margin
}

// RoundedArc is a published longitude range going from From to To by
// increasing longitude; From > To means it passes through 0°.
type RoundedArc struct{ From, To float64 }

// roundArcOutward rounds the unwrapped range [lo, hi] (hi-lo < 360) to the
// API grid by flooring lo and ceiling hi. The result contains the rounded
// value of every longitude in [lo, hi], so it contains the published
// reference longitude and loses no sign that rounding could produce.
func roundArcOutward(lo, hi float64) RoundedArc {
	return RoundedArc{From: Normalize(floorGrid(lo)), To: Normalize(ceilGrid(hi))}
}

func floorGrid(v float64) float64 {
	s := v * lonScale
	if r := math.Round(s); math.Abs(s-r) < gridEps {
		return r / lonScale
	}
	return math.Floor(s) / lonScale
}

func ceilGrid(v float64) float64 {
	s := v * lonScale
	if r := math.Round(s); math.Abs(s-r) < gridEps {
		return r / lonScale
	}
	return math.Ceil(s) / lonScale
}

func (a RoundedArc) span() float64 { return math.Mod(a.To-a.From+360, 360) }

// Contains reports whether lon lies on the arc, endpoints included.
func (a RoundedArc) Contains(lon float64) bool {
	return math.Mod(Normalize(lon)-a.From+360, 360) <= a.span()
}

// Signs lists the signs the arc touches in order from From. A sign whose
// first degree coincides with To is included, matching APISign at To.
func (a RoundedArc) Signs() []Sign {
	s := SignOf(a.From)
	out := []Sign{s}
	span := a.span()
	for k := 1; k < 12; k++ {
		next := Sign((int(s) + k) % 12)
		if math.Mod(float64(next)*30-a.From+360, 360) > span {
			break
		}
		out = append(out, next)
	}
	return out
}
