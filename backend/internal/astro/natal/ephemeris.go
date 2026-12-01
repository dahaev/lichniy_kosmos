package natal

import "time"

// Position is the apparent geocentric ecliptic longitude of a body relative
// to the true equinox of date, and its rate of change.
type Position struct {
	Longitude float64 // degrees, [0, 360)
	Speed     float64 // degrees per day; negative when retrograde
}

// Sky is the Earth orientation needed for houses and angles.
type Sky struct {
	SiderealTime float64 // Greenwich apparent sidereal time, degrees [0, 360)
	Obliquity    float64 // true obliquity of the ecliptic of date, degrees
}

// Ephemeris supplies positions and Earth orientation at an instant. It is
// declared here, at the consumer (ASTRO-01 §8 п. 4); internal/astro/ephemeris
// implements it. Implementations must be safe for concurrent use and must
// not perform I/O.
type Ephemeris interface {
	Position(b Body, t time.Time) (Position, error)
	Sky(t time.Time) (Sky, error)
}
