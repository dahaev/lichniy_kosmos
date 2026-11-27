package astro01

import "math"

// lonScale is the API precision of longitudes: 0.0001°.
const lonScale = 1e4

// gridEps absorbs binary representation error when a value already lies on
// the 0.0001° grid, so that outward rounding does not widen it by a step.
const gridEps = 1e-6

// APISign is the sign published in the API: the sign of the longitude rounded
// to 0.0001° and normalized to [0, 360). It always agrees with the published
// reference_longitude.
func APISign(lon float64) int { return Sign(RoundLon(lon)) }

// NearSignBoundary reports whether the full-precision longitude lies within
// margin degrees (inclusive) of a sign boundary. The sign_boundary warning is
// decided by this, never by the rounded value.
func NearSignBoundary(lon, margin float64) bool {
	lon = NormalizeDeg(lon)
	nearest := math.Round(lon/30) * 30
	return math.Abs(lon-nearest) <= margin
}

// Arc is a longitude range going from From to To by increasing longitude;
// From > To means it passes through 0°.
type Arc struct{ From, To float64 }

// RoundArcOutward rounds a full-precision range to the API precision by
// flooring From and ceiling To. The result contains RoundLon of every
// longitude in the original arc, so it contains the published
// reference_longitude and loses no sign that rounding could produce.
func RoundArcOutward(from, to float64) Arc {
	return Arc{From: NormalizeDeg(floorGrid(from)), To: NormalizeDeg(ceilGrid(to))}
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

func (a Arc) span() float64 { return math.Mod(a.To-a.From+360, 360) }

// Contains reports whether lon lies on the arc, endpoints included.
func (a Arc) Contains(lon float64) bool {
	return math.Mod(NormalizeDeg(lon)-a.From+360, 360) <= a.span()
}

// Signs lists the signs the arc touches, in order from From. A sign whose
// first degree coincides with To is included, matching APISign at To.
func (a Arc) Signs() []int {
	s := Sign(a.From)
	out := []int{s}
	span := a.span()
	for k := 1; k < 12; k++ {
		boundary := float64((s+k)%12) * 30
		if math.Mod(boundary-a.From+360, 360) > span {
			break
		}
		out = append(out, (s+k)%12)
	}
	return out
}
