package artifacts

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
)

// Chart is the contract Chart as stored in the order snapshot. The renderers
// draw exactly what the server calculated: nothing here computes astronomy.
type Chart struct {
	Version   string         `json:"version"`
	Mode      string         `json:"mode"`
	TimeBasis ChartTimeBasis `json:"time_basis"`
	Bodies    []ChartBody    `json:"bodies"`
	Aspects   []ChartAspect  `json:"aspects"`
	Houses    []ChartHouse   `json:"houses"`
	Angles    *ChartAngles   `json:"angles"`
	Warnings  []ChartWarning `json:"warnings"`
}

// ChartTimeBasis is the contract ChartTimeBasis.
type ChartTimeBasis struct {
	ReferenceMoment    string `json:"reference_moment"`
	UncertaintyMinutes int    `json:"uncertainty_minutes"`
}

// ChartBody is the contract ChartBody.
type ChartBody struct {
	ID                 string          `json:"id"`
	ReferenceLongitude float64         `json:"reference_longitude"`
	Sign               string          `json:"sign"`
	PossibleSigns      []string        `json:"possible_signs"`
	Retrograde         *bool           `json:"retrograde"`
	LongitudeRange     *LongitudeRange `json:"longitude_range"`
}

// LongitudeRange is the contract LongitudeRange.
type LongitudeRange struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// ChartAspect is the contract ChartAspect.
type ChartAspect struct {
	A    string  `json:"a"`
	B    string  `json:"b"`
	Kind string  `json:"kind"`
	Orb  float64 `json:"orb_deg"`
}

// ChartHouse is the contract ChartHouse.
type ChartHouse struct {
	Number    int     `json:"number"`
	Longitude float64 `json:"longitude"`
}

// ChartAngles is the contract ChartAngles.
type ChartAngles struct {
	ASC float64 `json:"asc"`
	MC  float64 `json:"mc"`
	DSC float64 `json:"dsc"`
	IC  float64 `json:"ic"`
}

// ChartWarning is the contract ChartWarning.
type ChartWarning struct {
	Code string `json:"code"`
	Body string `json:"body,omitempty"`
}

// BodyIDs is the order of Chart.bodies (Sun → Pluto).
var BodyIDs = []string{"sun", "moon", "mercury", "venus", "mars", "jupiter", "saturn", "uranus", "neptune", "pluto"}

// SignIDs is the order of the zodiac from 0° Aries.
var SignIDs = []string{"aries", "taurus", "gemini", "cancer", "leo", "virgo", "libra", "scorpio", "sagittarius", "capricorn", "aquarius", "pisces"}

// ErrChartInvalid: a wheel is drawn whole or not at all (SCR-06 §0.7).
var ErrChartInvalid = errors.New("artifacts: chart is invalid")

// ParseChart decodes and checks the stored chart.
func ParseChart(raw []byte) (Chart, error) {
	var c Chart
	if err := json.Unmarshal(raw, &c); err != nil {
		return Chart{}, fmt.Errorf("%w: %w", ErrChartInvalid, err)
	}
	if err := c.validate(); err != nil {
		return Chart{}, err
	}
	return c, nil
}

func validLongitude(v float64) bool { return !math.IsNaN(v) && v >= 0 && v < 360 }

func (c Chart) validate() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", ErrChartInvalid, fmt.Sprintf(format, a...))
	}
	if len(c.Bodies) != len(BodyIDs) {
		return bad("expected %d bodies, got %d", len(BodyIDs), len(c.Bodies))
	}
	seen := map[string]bool{}
	for _, b := range c.Bodies {
		if !slices.Contains(BodyIDs, b.ID) || seen[b.ID] {
			return bad("body %q", b.ID)
		}
		seen[b.ID] = true
		if !validLongitude(b.ReferenceLongitude) || !slices.Contains(SignIDs, b.Sign) {
			return bad("%s: position", b.ID)
		}
		if r := b.LongitudeRange; r != nil && (!validLongitude(r.From) || !validLongitude(r.To)) {
			return bad("%s: interval", b.ID)
		}
	}
	for _, a := range c.Aspects {
		if !seen[a.A] || !seen[a.B] {
			return bad("aspect %s-%s", a.A, a.B)
		}
	}
	for _, h := range c.Houses {
		if !validLongitude(h.Longitude) {
			return bad("house %d", h.Number)
		}
	}
	if a := c.Angles; a != nil && !(validLongitude(a.ASC) && validLongitude(a.MC) && validLongitude(a.DSC) && validLongitude(a.IC)) {
		return bad("angles")
	}
	return nil
}

// Body returns the body with id.
func (c Chart) Body(id string) ChartBody {
	for _, b := range c.Bodies {
		if b.ID == id {
			return b
		}
	}
	return ChartBody{}
}

// --- Geometry: a port of frontend/src/chart/chartGeometry.ts -------------

// Angles are radians, counter-clockwise, 0 = 3 o'clock (y up); radius 1 is
// the outer edge of the zodiac band. WebGL, the SVG wheel of SCR-07 and the
// PDF share this model, so a body lands on the same angle everywhere.
const (
	tau = 2 * math.Pi
	deg = math.Pi / 180
)

// Ring radii (frontend RINGS).
const (
	ringZodiacOuter = 1.0
	ringZodiacInner = 0.86
	ringGlyphs      = 0.72
	ringBodies      = 0.615
	ringHouseNums   = 0.557
	ringAspects     = 0.5
)

func normalize(a float64) float64 {
	a = math.Mod(a, tau)
	if a < 0 {
		a += tau
	}
	return a
}

// longitudeAngle: the reference stands at 9 o'clock, longitudes grow
// counter-clockwise (Р-D12).
func longitudeAngle(longitude, reference float64) float64 {
	return normalize(math.Pi + (longitude-reference)*deg)
}

// polar returns screen coordinates (y down).
func polar(r, a float64) (x, y float64) { return r * math.Cos(a), -r * math.Sin(a) }

func sweep(from, to float64) float64 { return normalize(to - from) }

func angularDistance(a, b float64) float64 {
	d := math.Abs(normalize(a) - normalize(b))
	return math.Min(d, tau-d)
}

// spreadLabels spreads glyphs that would overlap, keeping their order around
// the circle (Р-D7); the same algorithm as the frontend.
func spreadLabels(angles []float64, sep float64) []float64 {
	n := len(angles)
	out := make([]float64, n)
	if n == 0 {
		return out
	}
	if float64(n)*sep >= tau {
		for i := range out {
			out[i] = normalize(float64(i) / float64(n) * tau)
		}
		return out
	}
	type item struct {
		angle float64
		index int
	}
	order := make([]item, n)
	for i, a := range angles {
		order[i] = item{normalize(a), i}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].angle < order[j].angle })
	widest, gapAt := 0.0, 0
	for i, it := range order {
		next := order[(i+1)%n]
		gap := next.angle - it.angle
		if i == n-1 {
			gap = next.angle + tau - it.angle
		}
		if gap > widest {
			widest, gapAt = gap, (i+1)%n
		}
	}
	base := order[gapAt].angle
	walk := make([]item, n)
	for k := range walk {
		it := order[(gapAt+k)%n]
		walk[k] = item{base + sweep(base, it.angle), it.index}
	}
	type cluster struct {
		first, count int
		center       float64
	}
	span := func(c cluster) float64 { return float64(c.count-1) * sep }
	clusters := make([]cluster, n)
	for i, it := range walk {
		clusters[i] = cluster{i, 1, it.angle}
	}
	for changed := true; changed; {
		changed = false
		var merged []cluster
		for _, c := range clusters {
			if len(merged) > 0 {
				prev := merged[len(merged)-1]
				if c.center-span(c)/2-(prev.center+span(prev)/2) < sep-1e-9 {
					count := prev.count + c.count
					sum := 0.0
					for k := prev.first; k < prev.first+count; k++ {
						sum += walk[k].angle
					}
					merged[len(merged)-1] = cluster{prev.first, count, sum / float64(count)}
					changed = true
					continue
				}
			}
			merged = append(merged, c)
		}
		clusters = merged
	}
	for _, c := range clusters {
		start := c.center - span(c)/2
		for k := 0; k < c.count; k++ {
			out[walk[c.first+k].index] = normalize(start + float64(k)*sep)
		}
	}
	return out
}

// Geometry is the drawn wheel.
type Geometry struct {
	Reference float64 // longitude at 9 o'clock: ASC in known, 0° Aries otherwise
	ByASC     bool
	Signs     []SignSector
	Bodies    []BodyPlacement
	Houses    []HouseCusp // nil outside known
	Axes      map[string]float64
}

// SignSector is one 30° sector.
type SignSector struct {
	ID              string
	Start, Mid, End float64
	Possible        bool
}

// BodyPlacement is a body on the wheel.
type BodyPlacement struct {
	ChartBody
	Angle, LabelAngle float64
	Displaced         bool
	Range             *[2]float64
}

// HouseCusp is a house cusp with the middle of its house.
type HouseCusp struct {
	Number     int
	Angle, Mid float64
}

// LabelSeparation is the smallest angle between two body glyphs in the PDF.
const LabelSeparation = 7.5 * deg

// NewGeometry lays out the wheel.
func NewGeometry(c Chart, sep float64) Geometry {
	g := Geometry{}
	known := c.Mode == "known"
	if known && c.Angles != nil {
		g.Reference, g.ByASC = c.Angles.ASC, true
	}
	at := func(l float64) float64 { return longitudeAngle(l, g.Reference) }

	uncertain := map[string]bool{}
	for _, b := range c.Bodies {
		if len(b.PossibleSigns) > 1 {
			for _, s := range b.PossibleSigns {
				uncertain[s] = true
			}
		}
	}
	for i, id := range SignIDs {
		start := at(float64(i) * 30)
		g.Signs = append(g.Signs, SignSector{ID: id, Start: start, Mid: normalize(start + 15*deg), End: normalize(start + 30*deg), Possible: uncertain[id]})
	}

	angles := make([]float64, len(BodyIDs))
	for i, id := range BodyIDs {
		angles[i] = at(c.Body(id).ReferenceLongitude)
	}
	labels := spreadLabels(angles, sep)
	for i, id := range BodyIDs {
		b := c.Body(id)
		p := BodyPlacement{ChartBody: b, Angle: angles[i], LabelAngle: labels[i], Displaced: angularDistance(angles[i], labels[i]) > 1e-6}
		if r := b.LongitudeRange; r != nil {
			p.Range = &[2]float64{at(r.From), at(r.To)}
		}
		g.Bodies = append(g.Bodies, p)
	}
	if known && len(c.Houses) == 12 {
		cusps := slices.Clone(c.Houses)
		sort.Slice(cusps, func(i, j int) bool { return cusps[i].Number < cusps[j].Number })
		for i, h := range cusps {
			a := at(h.Longitude)
			next := at(cusps[(i+1)%12].Longitude)
			g.Houses = append(g.Houses, HouseCusp{Number: h.Number, Angle: a, Mid: normalize(a + sweep(a, next)/2)})
		}
	}
	if known && c.Angles != nil {
		g.Axes = map[string]float64{"asc": at(c.Angles.ASC), "mc": at(c.Angles.MC), "dsc": at(c.Angles.DSC), "ic": at(c.Angles.IC)}
	}
	return g
}

// DegreeInSign is the display degree within the sign, to the minute.
func DegreeInSign(longitude float64) (d, m int) {
	total := int(math.Round(math.Mod(longitude, 30) * 60))
	if total >= 30*60 {
		total = 30*60 - 1
	}
	return total / 60, total % 60
}
