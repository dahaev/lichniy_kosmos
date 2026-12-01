// Package natal builds a natal chart by the natal/2 rules (ARCH §12.1,
// decision 37; interval algorithm and thresholds — §12.5 Q4-b, Q4-c).
//
// Everything here is a pure function of the input and the Ephemeris: no I/O,
// no clock, no global state. All classifications (sign boundary, aspects,
// orbs, retrograde motion) use full precision; rounding to the API grid
// happens only when the chart is serialized (json.go).
package natal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/houses"
)

// Version is Chart.version: the rules and format of the calculation.
const Version = "natal/2"

// SignMargin is the sign-boundary tolerance, degrees (ARCH §12.1).
const SignMargin = 0.02

// Retrograde is the retrograde flag; Undetermined is published as null and
// occurs only in Range and Unknown.
type Retrograde int8

// Retrograde values.
const (
	Direct Retrograde = iota
	RetrogradeMotion
	Undetermined
)

// Span is the unwrapped longitude interval a body covers over the time span:
// Min ≤ reference ≤ Max on one continuous scale, Max − Min < 360.
type Span struct{ Min, Max float64 }

// BodyState is one body of the chart, at full precision.
type BodyState struct {
	Body       Body
	Longitude  float64 // at the reference moment, [0, 360)
	Speed      float64 // at the reference moment, °/day
	Retrograde Retrograde
	// Span is set in Range and Unknown only.
	Span *Span
	// PossibleSigns always contains the published sign.
	PossibleSigns []Sign
}

// Aspect is an aspect between two different bodies, A before B.
type Aspect struct {
	A, B Body
	Kind AspectKind
	// Orb is the deviation from the exact angle, Known only (degrees).
	Orb float64
}

// WarningCode is the contract ChartWarningCode.
type WarningCode string

// Warning codes.
const (
	WarnHousesUnavailable WarningCode = "houses_unavailable"
	WarnSignBoundary      WarningCode = "sign_boundary"
)

// NoBody marks a warning about the chart as a whole.
const NoBody Body = -1

// Warning is a chart warning, optionally about one body.
type Warning struct {
	Code WarningCode
	Body Body // NoBody for chart-level warnings
}

// Chart is the calculated chart at full precision. MarshalJSON renders the
// contract Chart with the approved rounding.
type Chart struct {
	Version string
	Mode    Mode
	// Reference is the moment of the published longitudes: the birth moment
	// (Known), the interval middle (Range) or local noon (Unknown). In
	// Unknown it is a computational reference, never a birth time.
	Reference   time.Time
	Uncertainty time.Duration // Range only
	Bodies      [BodyCount]BodyState
	Aspects     []Aspect
	Houses      []float64 // 12 Placidus cusps; Known only, nil when unavailable
	Angles      *houses.Angles
	Warnings    []Warning
}

// ErrNumerical marks a calculation that produced a non-finite or
// inconsistent value; such a chart is never returned.
var ErrNumerical = errors.New("natal: numerical failure")

// Build calculates the chart. Errors wrap ErrInvalidInput for bad input,
// ErrNumerical for an internal inconsistency, or come from the ephemeris or
// the context.
func Build(ctx context.Context, eph Ephemeris, in Input) (Chart, error) {
	s, err := in.resolve()
	if err != nil {
		return Chart{}, err
	}
	c := Chart{Version: Version, Mode: in.Mode, Reference: s.ref, Aspects: []Aspect{}, Warnings: []Warning{}}
	switch in.Mode {
	case Known:
		err = buildKnown(ctx, eph, in, &c)
	case Range:
		c.Uncertainty = in.Uncertainty
		err = buildInterval(ctx, eph, s, rangeStep, &c)
	case Unknown:
		err = buildInterval(ctx, eph, s, unknownStep, &c)
	}
	if err != nil {
		return Chart{}, err
	}
	if err := c.check(); err != nil {
		return Chart{}, err
	}
	return c, nil
}

func buildKnown(ctx context.Context, eph Ephemeris, in Input, c *Chart) error {
	for _, b := range Bodies {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err := eph.Position(b, c.Reference)
		if err != nil {
			return err
		}
		st := BodyState{Body: b, Longitude: p.Longitude, Speed: p.Speed, PossibleSigns: []Sign{APISign(p.Longitude)}}
		// Known: by the sign of the computed speed; zero speed is direct.
		if !b.luminary() && p.Speed < 0 {
			st.Retrograde = RetrogradeMotion
		}
		c.Bodies[b] = st
	}
	for i := range BodyCount {
		for j := i + 1; j < BodyCount; j++ {
			s := Separation(c.Bodies[i].Longitude, c.Bodies[j].Longitude)
			if k, ok := aspectWithin(s, s); ok {
				c.Aspects = append(c.Aspects, Aspect{A: Bodies[i], B: Bodies[j], Kind: k, Orb: math.Abs(s - k.Angle())})
			}
		}
	}

	sky, err := eph.Sky(c.Reference)
	if err != nil {
		return err
	}
	ramc := Normalize(sky.SiderealTime + in.Longitude)
	if a, err := houses.ComputeAngles(ramc, sky.Obliquity, in.Latitude); err == nil {
		c.Angles = &a
	} else if !houseFailure(err) {
		return err
	}
	if cusps, err := houses.Placidus(ramc, sky.Obliquity, in.Latitude); err == nil {
		c.Houses = cusps[:]
	} else if houseFailure(err) {
		// Placidus is undefined or unreliable here; no other system is
		// substituted (ARCH §12.1, Q4-c).
		c.Warnings = append(c.Warnings, Warning{Code: WarnHousesUnavailable, Body: NoBody})
	} else {
		return err
	}
	for _, b := range c.Bodies {
		if NearSignBoundary(b.Longitude, SignMargin) {
			c.Warnings = append(c.Warnings, Warning{Code: WarnSignBoundary, Body: b.Body})
		}
	}
	return nil
}

func houseFailure(err error) bool {
	return errors.Is(err, houses.ErrPolar) || errors.Is(err, houses.ErrDegenerate) || errors.Is(err, houses.ErrNoConvergence)
}

// check enforces the output invariants: finite values in range, the
// published sign among the possible signs, the reference inside the span.
func (c *Chart) check() error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrNumerical, fmt.Sprintf(format, args...))
	}
	for _, b := range c.Bodies {
		if !finite(b.Longitude, b.Speed) || b.Longitude < 0 || b.Longitude >= 360 {
			return bad("%s: longitude %v speed %v", b.Body, b.Longitude, b.Speed)
		}
		if c.Mode == Known && b.Retrograde == Undetermined {
			return bad("%s: undetermined retrograde in known", b.Body)
		}
		sign := APISign(b.Longitude)
		found := false
		for _, s := range b.PossibleSigns {
			found = found || s == sign
		}
		if !found {
			return bad("%s: sign %s not among possible signs %v", b.Body, sign, b.PossibleSigns)
		}
		if b.Span != nil {
			if !finite(b.Span.Min, b.Span.Max) || b.Span.Max-b.Span.Min >= 360 || b.Span.Max < b.Span.Min {
				return bad("%s: span %+v", b.Body, *b.Span)
			}
			if !b.Span.rounded().Contains(RoundLongitude(b.Longitude)) {
				return bad("%s: published range does not contain the reference longitude", b.Body)
			}
		}
	}
	for _, a := range c.Aspects {
		if !finite(a.Orb) || a.Orb < 0 {
			return bad("aspect %s–%s: orb %v", a.A, a.B, a.Orb)
		}
	}
	if c.Angles != nil && !finite(c.Angles.ASC, c.Angles.MC, c.Angles.DSC, c.Angles.IC) {
		return bad("angles %+v", *c.Angles)
	}
	if !finite(c.Houses...) {
		return bad("houses %v", c.Houses)
	}
	return nil
}

func (s Span) rounded() RoundedArc { return roundArcOutward(s.Min, s.Max) }

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
