package natal

import (
	"fmt"
	"math"
)

// AspectKind is one of the five major aspects (contract AspectKind).
type AspectKind int

// Aspect kinds.
const (
	Conjunction AspectKind = iota
	Sextile
	Square
	Trine
	Opposition
)

// Aspect angles and orbs, identical for all bodies (ARCH §12.1, decision 37).
var aspectTable = [...]struct {
	id         string
	angle, orb float64
}{
	{"conjunction", 0, 8},
	{"sextile", 60, 4},
	{"square", 90, 6},
	{"trine", 120, 6},
	{"opposition", 180, 8},
}

// AspectKinds lists the aspect kinds in table order.
var AspectKinds = [...]AspectKind{Conjunction, Sextile, Square, Trine, Opposition}

// ID is the contract AspectKind.
func (k AspectKind) ID() string {
	if k < 0 || int(k) >= len(aspectTable) {
		return fmt.Sprintf("aspect(%d)", int(k))
	}
	return aspectTable[k].id
}

func (k AspectKind) String() string { return k.ID() }

// Angle is the exact aspect angle, degrees.
func (k AspectKind) Angle() float64 { return aspectTable[k].angle }

// Orb is the allowed deviation, degrees; the boundary is inclusive.
func (k AspectKind) Orb() float64 { return aspectTable[k].orb }

// aspectWithin returns the aspect whose orb contains the whole separation
// interval [smin, smax] ⊆ [0, 180], boundaries inclusive. The orbs do not
// overlap, so at most one kind matches.
func aspectWithin(smin, smax float64) (AspectKind, bool) {
	for _, k := range AspectKinds {
		if smin >= k.Angle()-k.Orb() && smax <= k.Angle()+k.Orb() {
			return k, true
		}
	}
	return 0, false
}

// separationRange folds the unwrapped longitude difference interval
// [lo, hi] into the range of angular separations |wrap(d)| it covers.
// Separation is 0 at multiples of 360° and 180 at 180° + k·360°.
func separationRange(lo, hi float64) (smin, smax float64) {
	if hi-lo >= 360 {
		return 0, 180
	}
	a, b := math.Abs(Wrap(lo)), math.Abs(Wrap(hi))
	smin, smax = min(a, b), max(a, b)
	if math.Ceil(lo/360)*360 <= hi {
		smin = 0
	}
	if math.Ceil((lo-180)/360)*360+180 <= hi {
		smax = 180
	}
	return smin, smax
}
