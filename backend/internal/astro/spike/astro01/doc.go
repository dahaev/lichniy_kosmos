// Package astro01 is the ASTRO-01 technical spike: a throwaway proof of
// concept that checks github.com/codermana/astronomy-go against JPL Horizons
// before any production ephemeris adapter is written.
//
// It is a separate Go module on purpose: the dependency stays out of the
// backend go.mod, and nothing in the backend may import this package.
// Findings are recorded in docs/architecture/ASTRO_01_EPHEMERIS_SPIKE.md.
package astro01
