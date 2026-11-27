package astro01

import (
	"errors"
	"fmt"
	"math"
	"time"

	astronomy "github.com/codermana/astronomy-go"
)

// Body is one of the ten chart bodies.
type Body int

// Chart bodies in the order used throughout the spike.
const (
	Sun Body = iota
	Moon
	Mercury
	Venus
	Mars
	Jupiter
	Saturn
	Uranus
	Neptune
	Pluto
)

// Bodies lists all chart bodies.
var Bodies = [10]Body{Sun, Moon, Mercury, Venus, Mars, Jupiter, Saturn, Uranus, Neptune, Pluto}

var bodyInfo = [10]struct {
	name    string
	lib     astronomy.Body
	horizon string
}{
	{"Sun", astronomy.BodySun, "10"},
	{"Moon", astronomy.BodyMoon, "301"},
	{"Mercury", astronomy.BodyMercury, "199"},
	{"Venus", astronomy.BodyVenus, "299"},
	{"Mars", astronomy.BodyMars, "499"},
	{"Jupiter", astronomy.BodyJupiter, "599"},
	{"Saturn", astronomy.BodySaturn, "699"},
	{"Uranus", astronomy.BodyUranus, "799"},
	{"Neptune", astronomy.BodyNeptune, "899"},
	{"Pluto", astronomy.BodyPluto, "999"},
}

// ErrUnknownBody is returned for a Body outside the ten chart bodies.
var ErrUnknownBody = errors.New("unknown body")

func (b Body) valid() bool { return b >= Sun && b <= Pluto }

func (b Body) String() string {
	if !b.valid() {
		return fmt.Sprintf("Body(%d)", int(b))
	}
	return bodyInfo[b].name
}

// HorizonsID is the JPL Horizons COMMAND id of the body centre.
func (b Body) HorizonsID() string { return bodyInfo[b].horizon }

// j2000JD is the Julian date of the J2000 epoch, the zero of AstroTime.
const j2000JD = 2451545.0

// Instant is a moment carrying both UT and TT, as the engine needs both.
type Instant struct{ t astronomy.AstroTime }

// FromUTC builds an Instant from a civil UTC time. UTC is treated as UT1
// (|UT1-UTC| < 0.9 s); TT comes from the library's Delta T model.
func FromUTC(t time.Time) Instant { return Instant{t: astronomy.TimeFromTime(t)} }

// FromJDUT builds an Instant from a Julian date in UT.
func FromJDUT(jd float64) Instant { return Instant{t: astronomy.TimeFromDays(jd - j2000JD)} }

// FromJDTT builds an Instant from a Julian date in Terrestrial Time, which
// bypasses the Delta T model entirely.
func FromJDTT(jd float64) Instant { return Instant{t: astronomy.TerrestrialTime(jd - j2000JD)} }

// JDTT returns the Julian date in Terrestrial Time.
func (i Instant) JDTT() float64 { return i.t.TT + j2000JD }

// JDUT returns the Julian date in UT.
func (i Instant) JDUT() float64 { return i.t.UT + j2000JD }

// AstroTime exposes the underlying library time for spike tooling.
func (i Instant) AstroTime() astronomy.AstroTime { return i.t }

// AddDays shifts the instant by days of uniform TT.
func (i Instant) AddDays(days float64) Instant {
	return Instant{t: astronomy.TerrestrialTime(i.t.TT + days)}
}

// Position is the apparent geocentric ecliptic longitude of a body relative
// to the true equinox of date, with its rate of change.
type Position struct {
	Lon   float64 // degrees, [0, 360)
	Speed float64 // degrees per day of TT; negative when retrograde
}

// DefaultSpeedStep is the half-width of the central difference used for
// Position.Speed, in days (≈14.4 minutes).
const DefaultSpeedStep = 0.01

// Engine computes positions. The zero value is usable.
type Engine struct {
	// SpeedStep overrides DefaultSpeedStep when positive.
	SpeedStep float64
}

// Longitude returns the apparent geocentric ecliptic longitude of date in
// degrees, [0, 360). Light time and aberration are applied as upstream
// GeoVector does; the Moon has no aberration correction there by design.
func (Engine) Longitude(b Body, at Instant) (float64, error) {
	if !b.valid() {
		return 0, ErrUnknownBody
	}
	// AstroTime caches nutation in place, so each call works on its own copy.
	t := at.t
	vec, err := astronomy.GeoVector(bodyInfo[b].lib, t, astronomy.AberrationCorrected)
	if err != nil {
		return 0, fmt.Errorf("geo vector %s: %w", b, err)
	}
	return NormalizeDeg(astronomy.EclipticFromEquator(vec).Elon), nil
}

// Position returns longitude and speed. Speed is a central difference over
// ±SpeedStep, unwrapped across 0°/360°.
func (e Engine) Position(b Body, at Instant) (Position, error) {
	h := e.SpeedStep
	if h <= 0 {
		h = DefaultSpeedStep
	}
	lon, err := e.Longitude(b, at)
	if err != nil {
		return Position{}, err
	}
	before, err := e.Longitude(b, at.AddDays(-h))
	if err != nil {
		return Position{}, err
	}
	after, err := e.Longitude(b, at.AddDays(h))
	if err != nil {
		return Position{}, err
	}
	return Position{Lon: lon, Speed: SignedDelta(before, after) / (2 * h)}, nil
}

// Positions returns all ten bodies at one instant.
func (e Engine) Positions(at Instant) ([10]Position, error) {
	var out [10]Position
	for _, b := range Bodies {
		p, err := e.Position(b, at)
		if err != nil {
			return out, err
		}
		out[b] = p
	}
	return out, nil
}

// SiderealTime returns Greenwich apparent sidereal time in degrees, [0, 360).
func SiderealTime(at Instant) float64 {
	t := at.t
	return NormalizeDeg(astronomy.SiderealTime(&t) * 15)
}

// TrueObliquity returns the true obliquity of the ecliptic of date in degrees.
func TrueObliquity(at Instant) float64 {
	t := at.t
	return astronomy.EarthTilt(&t).Tobl
}

// MeanObliquity returns the mean obliquity of the ecliptic of date in degrees.
func MeanObliquity(at Instant) float64 {
	t := at.t
	return astronomy.EarthTilt(&t).Mobl
}

// NormalizeDeg maps any angle to [0, 360).
func NormalizeDeg(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	if a >= 360 {
		a = 0
	}
	return a
}

// SignedDelta returns to-from wrapped into (-180, 180].
func SignedDelta(from, to float64) float64 {
	d := math.Mod(to-from, 360)
	switch {
	case d > 180:
		d -= 360
	case d <= -180:
		d += 360
	}
	return d
}

// RoundLon rounds a longitude to the API precision of 0.0001° and keeps the
// result in [0, 360).
func RoundLon(lon float64) float64 {
	return NormalizeDeg(math.Round(lon*1e4) / 1e4)
}

// Sign returns the zodiac sign index 0..11 of a longitude.
func Sign(lon float64) int { return int(NormalizeDeg(lon) / 30) }
