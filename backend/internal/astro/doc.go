// Package astro is the astronomical core: natal charts as pure functions
// without I/O, network, database or other backend modules.
//
//   - astro/natal builds the contract Chart by the natal/2 rules and
//     declares the Ephemeris interface it consumes;
//   - astro/ephemeris adapts the approved engine (astronomy-go v0.4.0);
//   - astro/houses computes the angles and Placidus cusps.
//
// Rules: docs/architecture/ARCHITECTURE_MVP_v2.md §12; allowed dependencies
// are listed in §5.1a and enforced by internal/archtest and depguard.
package astro
