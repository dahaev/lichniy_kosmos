// Package ephemeris adapts Astronomy Engine (github.com/codermana/astronomy-go
// v0.4.0, ASTRO-01) to natal.Ephemeris.
//
// Only the API surface approved in ASTRO-01 §9 is used: TimeFromTime,
// TerrestrialTime, GeoVector with aberration, EclipticFromEquator,
// SiderealTime and EarthTilt. ObserverState (defective in the port), the
// Set* functions, Reset and StateProvider are never called: they mutate
// global engine state.
package ephemeris

import (
	"errors"
	"fmt"
	"math"
	"time"

	astronomy "github.com/codermana/astronomy-go"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
)

// Version identifies the engine for chart_version (ARCH §12.3).
const Version = "astronomy-go/v0.4.0"

// SpeedStep is the half-width of the central difference used for speeds, in
// days of TT (≈ 14.4 min; ASTRO-01 §9).
const SpeedStep = 0.01

// ErrUnknownBody is returned for a body outside the ten chart bodies.
var ErrUnknownBody = errors.New("ephemeris: unknown body")

var engineBodies = [natal.BodyCount]astronomy.Body{
	astronomy.BodySun, astronomy.BodyMoon, astronomy.BodyMercury, astronomy.BodyVenus,
	astronomy.BodyMars, astronomy.BodyJupiter, astronomy.BodySaturn, astronomy.BodyUranus,
	astronomy.BodyNeptune, astronomy.BodyPluto,
}

// Engine implements natal.Ephemeris. It holds no mutable state of its own and
// is safe for concurrent use; create it with New.
type Engine struct{}

var _ natal.Ephemeris = (*Engine)(nil)

// New returns a ready engine. It warms the engine's Pluto segment cache for
// 1899–2031 so that requests never pay the cold-start cost under the
// engine's global mutex (ASTRO-01 §8 п. 9).
func New() (*Engine, error) {
	e := &Engine{}
	for y := 1895; y <= 2035; y += 5 {
		at := astronomy.TimeFromTime(time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC))
		if _, err := e.longitude(natal.Pluto, at); err != nil {
			return nil, fmt.Errorf("ephemeris: warm Pluto cache: %w", err)
		}
	}
	return e, nil
}

// Position returns the apparent geocentric ecliptic longitude of date and
// its speed. UTC is taken as UT1 and TT comes from the engine's ΔT model
// (Espenak–Meeus), as approved for the MVP (ASTRO-01 §8 п. 6).
func (e *Engine) Position(b natal.Body, t time.Time) (natal.Position, error) {
	return e.position(b, astronomy.TimeFromTime(t))
}

// PositionTT is Position for a Julian date in Terrestrial Time; it bypasses
// the ΔT model and is used for comparison with JPL Horizons.
func (e *Engine) PositionTT(b natal.Body, jdTT float64) (natal.Position, error) {
	return e.position(b, astronomy.TerrestrialTime(jdTT-j2000))
}

// Sky returns Greenwich apparent sidereal time and the true obliquity.
func (e *Engine) Sky(t time.Time) (natal.Sky, error) {
	return sky(astronomy.TimeFromTime(t))
}

// SkyUT is Sky for a Julian date in UT, for comparison with JPL Horizons.
func (e *Engine) SkyUT(jdUT float64) (natal.Sky, error) {
	return sky(astronomy.TimeFromDays(jdUT - j2000))
}

// DeltaT returns TT − UT in seconds at a UT Julian date (engine model).
func DeltaT(jdUT float64) float64 {
	at := astronomy.TimeFromDays(jdUT - j2000)
	return (at.TT - at.UT) * 86400
}

const j2000 = 2451545.0

func sky(at astronomy.AstroTime) (natal.Sky, error) {
	// AstroTime caches nutation in place: each call works on its own copy.
	t1, t2 := at, at
	s := natal.Sky{
		SiderealTime: natal.Normalize(astronomy.SiderealTime(&t1) * 15),
		Obliquity:    astronomy.EarthTilt(&t2).Tobl,
	}
	if !finite(s.SiderealTime, s.Obliquity) {
		return natal.Sky{}, errors.New("ephemeris: non-finite sidereal time or obliquity")
	}
	return s, nil
}

func (e *Engine) position(b natal.Body, at astronomy.AstroTime) (natal.Position, error) {
	lon, err := e.longitude(b, at)
	if err != nil {
		return natal.Position{}, err
	}
	before, err := e.longitude(b, astronomy.TerrestrialTime(at.TT-SpeedStep))
	if err != nil {
		return natal.Position{}, err
	}
	after, err := e.longitude(b, astronomy.TerrestrialTime(at.TT+SpeedStep))
	if err != nil {
		return natal.Position{}, err
	}
	p := natal.Position{Longitude: lon, Speed: natal.Wrap(after-before) / (2 * SpeedStep)}
	if !finite(p.Speed) {
		return natal.Position{}, fmt.Errorf("ephemeris: non-finite speed of %s", b)
	}
	return p, nil
}

func (e *Engine) longitude(b natal.Body, at astronomy.AstroTime) (float64, error) {
	if !b.Valid() {
		return 0, ErrUnknownBody
	}
	vec, err := astronomy.GeoVector(engineBodies[b], at, astronomy.AberrationCorrected)
	if err != nil {
		return 0, fmt.Errorf("ephemeris: geo vector of %s: %w", b, err)
	}
	lon := astronomy.EclipticFromEquator(vec).Elon
	if !finite(lon) {
		return 0, fmt.Errorf("ephemeris: non-finite longitude of %s", b)
	}
	return natal.Normalize(lon), nil
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
