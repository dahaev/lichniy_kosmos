package natal

import (
	"context"
	"fmt"
	"math"
	"time"
)

// Interval algorithm parameters (ARCH §12.5 Q4-b).
const (
	rangeStep   = 5 * time.Minute  // grid step for Range
	unknownStep = 10 * time.Minute // grid step for Unknown
	// rootTolerance is the bisection tolerance for stations and extrema of
	// the longitude difference: 10⁻⁷ day.
	rootTolerance = time.Duration(1e-7 * 24 * float64(time.Hour))
	// stationSpeed is ε_v: below this |speed| (°/day) the direction of motion
	// is not trusted and Range/Unknown publish retrograde = null. It is four
	// times the largest speed error against JPL Horizons (5.1·10⁻⁴ °/day,
	// Mercury, ASTRO-01 §4).
	//
	// Grid coverage (Q4-b п. 3), measured on the engine for 1900–2030 every
	// 6 h: max |v′| is 0.199 °/day² for Mercury, ≤ 0.043 for the other
	// planets, 0.515 for the Moon. Within half a step (≤ 5 min) a planet's
	// speed changes by ≤ 6.9·10⁻⁴ °/day < ε_v, so a speed of the same sign
	// and above ε_v at both neighbouring nodes cannot vanish in between.
	// Between nodes the longitude departs from linear interpolation by
	// ≤ h²·max|λ″|/8 = 3.1·10⁻⁶° (Moon, h = 10 min).
	stationSpeed = 2e-3
)

// sample is a body's state at a grid node or a refinement point.
type sample struct {
	raw float64 // longitude, [0, 360)
	u   float64 // longitude unwrapped along the grid
	v   float64 // speed, °/day
}

// grid holds all bodies sampled at the same instants.
type grid struct {
	times []time.Time
	at    [][BodyCount]sample
}

func buildInterval(ctx context.Context, eph Ephemeris, s span, step time.Duration, c *Chart) error {
	g, err := sampleGrid(ctx, eph, s.start, s.end, step)
	if err != nil {
		return err
	}
	// Reference positions at the reference moment, placed on the unwrapped
	// scale through the preceding node.
	var ref [BodyCount]sample
	k := g.nodeBefore(s.ref)
	for _, b := range Bodies {
		p, err := eph.Position(b, s.ref)
		if err != nil {
			return err
		}
		ref[b] = g.unwrapAt(k, b, p)
	}

	for _, b := range Bodies {
		if err := ctx.Err(); err != nil {
			return err
		}
		lo, hi := ref[b].u, ref[b].u
		minSpeed := math.Abs(ref[b].v)
		stations := 0
		for i := range g.times {
			x := g.at[i][b]
			lo, hi = min(lo, x.u), max(hi, x.u)
			minSpeed = min(minSpeed, math.Abs(x.v))
		}
		// Longitude extrema inside the interval occur only at stations
		// (v = 0), found where the speed changes sign between nodes.
		for i := 1; i < len(g.times); i++ {
			if !signChange(g.at[i-1][b].v, g.at[i][b].v) {
				continue
			}
			stations++
			root, err := g.refine(eph, i, func(p [BodyCount]Position) float64 { return p[b].Speed }, b)
			if err != nil {
				return err
			}
			lo, hi = min(lo, root[b].u), max(hi, root[b].u)
		}
		if hi-lo+2*SignMargin >= 360 { // impossible within a day: the Moon moves < 16°
			return fmt.Errorf("%w: %s covers a full circle", ErrNumerical, b)
		}
		st := BodyState{Body: b, Longitude: ref[b].raw, Speed: ref[b].v, Span: &Span{Min: lo, Max: hi}}
		switch {
		case b.luminary():
			st.Retrograde = Direct
		case stations > 0 || minSpeed < stationSpeed:
			st.Retrograde = Undetermined
		case ref[b].v < 0:
			st.Retrograde = RetrogradeMotion
		}
		// Possible signs: signs touched by the span widened by the boundary
		// margin, after outward rounding (Q4-b п. 6, ASTRO-01 §8 п. 3).
		st.PossibleSigns = roundArcOutward(lo-SignMargin, hi+SignMargin).Signs()
		c.Bodies[b] = st
		if len(st.PossibleSigns) > 1 {
			c.Warnings = append(c.Warnings, Warning{Code: WarnSignBoundary, Body: b})
		}
	}

	return stableAspects(eph, g, ref, c)
}

// stableAspects keeps the aspects that hold over the whole interval: the
// separation range lies inside one orb entirely (Q4-b п. 7). No orb is
// published.
func stableAspects(eph Ephemeris, g grid, ref [BodyCount]sample, c *Chart) error {
	for i := range BodyCount {
		for j := i + 1; j < BodyCount; j++ {
			a, b := Bodies[i], Bodies[j]
			d0 := ref[a].u - ref[b].u
			lo, hi := d0, d0
			for n := range g.times {
				d := g.at[n][a].u - g.at[n][b].u
				lo, hi = min(lo, d), max(hi, d)
			}
			// Extrema of the difference inside the interval are where the
			// relative speed vanishes.
			for n := 1; n < len(g.times); n++ {
				w0 := g.at[n-1][a].v - g.at[n-1][b].v
				w1 := g.at[n][a].v - g.at[n][b].v
				if !signChange(w0, w1) {
					continue
				}
				root, err := g.refine(eph, n, func(p [BodyCount]Position) float64 { return p[a].Speed - p[b].Speed }, a, b)
				if err != nil {
					return err
				}
				d := root[a].u - root[b].u
				lo, hi = min(lo, d), max(hi, d)
			}
			if k, ok := aspectWithin(separationRange(lo, hi)); ok {
				c.Aspects = append(c.Aspects, Aspect{A: a, B: b, Kind: k})
			}
		}
	}
	return nil
}

func sampleGrid(ctx context.Context, eph Ephemeris, start, end time.Time, step time.Duration) (grid, error) {
	var g grid
	for t := start; ; t = t.Add(step) {
		if !t.Before(end) {
			t = end
		}
		g.times = append(g.times, t)
		if t.Equal(end) {
			break
		}
	}
	g.at = make([][BodyCount]sample, len(g.times))
	for i, t := range g.times {
		if err := ctx.Err(); err != nil {
			return g, err
		}
		for _, b := range Bodies {
			p, err := eph.Position(b, t)
			if err != nil {
				return g, err
			}
			if i == 0 {
				g.at[0][b] = sample{raw: p.Longitude, u: p.Longitude, v: p.Speed}
			} else {
				g.at[i][b] = g.unwrapAt(i-1, b, p)
			}
		}
	}
	return g, nil
}

// nodeBefore is the index of the last node not after t.
func (g grid) nodeBefore(t time.Time) int {
	k := 0
	for i, n := range g.times {
		if !n.After(t) {
			k = i
		}
	}
	return k
}

// unwrapAt places p on the unwrapped scale of body b through node i. The
// motion between neighbouring points (Moon ≤ 0.11° per 10 min) is far below
// 180°, so the shortest step is the true one (Q4-b п. 2).
func (g grid) unwrapAt(i int, b Body, p Position) sample {
	n := g.at[i][b]
	return sample{raw: p.Longitude, u: n.u + Wrap(p.Longitude-n.raw), v: p.Speed}
}

// refine bisects between nodes i−1 and i for the root of f, a function of
// the positions that changes sign there, to rootTolerance. It returns the
// samples of the given bodies at the root.
func (g grid) refine(eph Ephemeris, i int, f func([BodyCount]Position) float64, bodies ...Body) ([BodyCount]sample, error) {
	var pos [BodyCount]Position
	positionsAt := func(t time.Time) error {
		for _, b := range bodies {
			p, err := eph.Position(b, t)
			if err != nil {
				return err
			}
			pos[b] = p
		}
		return nil
	}
	lo, hi := g.times[i-1], g.times[i]
	var flo float64
	for _, b := range bodies {
		n := g.at[i-1][b]
		pos[b] = Position{Longitude: n.raw, Speed: n.v}
	}
	flo = f(pos)
	for hi.Sub(lo) > rootTolerance {
		mid := lo.Add(hi.Sub(lo) / 2)
		if err := positionsAt(mid); err != nil {
			return [BodyCount]sample{}, err
		}
		if fm := f(pos); signChange(flo, fm) {
			hi = mid
		} else {
			lo, flo = mid, fm
		}
	}
	mid := lo.Add(hi.Sub(lo) / 2)
	if err := positionsAt(mid); err != nil {
		return [BodyCount]sample{}, err
	}
	var out [BodyCount]sample
	for _, b := range bodies {
		out[b] = g.unwrapAt(i-1, b, pos[b])
	}
	return out, nil
}

// signChange reports whether the function crosses or touches zero between
// two values: opposite signs, or a zero at the right end.
func signChange(a, b float64) bool { return (a < 0) != (b < 0) || b == 0 }
