package artifacts

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// The printed wheel: the geometry of SCR-06/07 (same angles, rings and
// glyphs) drawn statically for paper and screen. Lines and glyphs are SVG;
// numbers and axis names are typeset by Typst over it (WheelLabel), so the
// PDF uses the site's fonts and never depends on fonts inside the SVG.

// wheelExtent is the half-size of the viewBox in wheel units: room for the
// axis names outside the zodiac band.
const wheelExtent = 1.16

// WheelLabel is a text placed over the wheel, in fractions of its side.
type WheelLabel struct {
	Text  string  `json:"text"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Kind  string  `json:"kind"` // house | axis | degree
	Faint bool    `json:"faint,omitempty"`
}

// Wheel is the rendered wheel.
type Wheel struct {
	SVG    []byte
	Labels []WheelLabel
}

// Palette of the wheel (ChartWheel.vue, DESIGN_SYSTEM §4).
const (
	colGold      = "#c8aa77"
	colGoldLight = "#e3c994"
	colText      = "#eee9df"
	colSilver    = "#b8c6dc"
)

type bodyLook struct {
	core, halo        float64
	light, deep, glow string
}

// bodyLooks: the planets of ChartWheel.vue (core and halo in CSS px of a
// 560 px wheel).
var bodyLooks = map[string]bodyLook{
	"sun":     {8.8, 36, "#fff6dc", "#e2b464", "#f6d9a0"},
	"moon":    {7, 24, "#f5f7fa", "#8e9aa8", "#dfe6ee"},
	"mercury": {4.1, 14, "#e2e6ec", "#7d8794", "#cfd8e3"},
	"venus":   {5.5, 20, "#fff7ea", "#d1b98f", "#f3e3c4"},
	"mars":    {5, 16, "#f2c0a6", "#9a4f3a", "#e7a88b"},
	"jupiter": {7.5, 25, "#f5e1bf", "#ad8150", "#ecca97"},
	"saturn":  {6, 20, "#f3e6c6", "#a8915f", "#e9d6a6"},
	"uranus":  {5, 16, "#e3f4f3", "#6fa3aa", "#bfe1e2"},
	"neptune": {5, 17, "#d3e0f7", "#4f68a2", "#a9bde6"},
	"pluto":   {3.3, 11, "#ddd3db", "#7e7383", "#cbbfcb"},
}

type svgWriter struct {
	b strings.Builder
	// unit is the size of one wheel unit in points on the page.
	unit float64
}

func (w *svgWriter) f(format string, a ...any) { fmt.Fprintf(&w.b, format, a...) }

// pt converts points on the page to wheel units.
func (w *svgWriter) pt(v float64) float64 { return v / w.unit }

func n(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.5f", v), "0"), ".")
}

func arcPath(r, from, to float64) string {
	// Counter-clockwise from → to on screen (y down): sweep-flag 0.
	s := sweep(from, to)
	x1, y1 := polar(r, from)
	x2, y2 := polar(r, to)
	large := 0
	if s > math.Pi {
		large = 1
	}
	return fmt.Sprintf("M%s %sA%s %s 0 %d 0 %s %s", n(x1), n(y1), n(r), n(r), large, n(x2), n(y2))
}

func circlePath(r float64) string {
	return fmt.Sprintf("M%s 0a%s %s 0 1 0 %s 0a%s %s 0 1 0 %s 0", n(-r), n(r), n(r), n(2*r), n(r), n(r), n(-2*r))
}

func sectorPath(r0, r1, from, to float64) string {
	ax, ay := polar(r1, from)
	bx, by := polar(r1, to)
	cx, cy := polar(r0, to)
	dx, dy := polar(r0, from)
	return fmt.Sprintf("M%s %sA%s %s 0 0 0 %s %sL%s %sA%s %s 0 0 1 %s %sZ",
		n(ax), n(ay), n(r1), n(r1), n(bx), n(by), n(cx), n(cy), n(r0), n(r0), n(dx), n(dy))
}

// glyphAt draws a 24-unit glyph centred at (x, y), size in wheel units.
func (w *svgWriter) glyphAt(g glyph, x, y, size, stroke float64, color string, opacity float64) {
	s := size / 24
	w.f(`<g transform="translate(%s %s) scale(%s) translate(-12 -12)" fill="none" stroke="%s" stroke-opacity="%s" stroke-width="%s" stroke-linecap="round" stroke-linejoin="round">`,
		n(x), n(y), n(s), color, n(opacity), n(stroke/s))
	for _, d := range g.strokes {
		w.f(`<path d="%s"/>`, d)
	}
	for _, d := range g.fills {
		w.f(`<path d="%s" fill="%s" stroke="none"/>`, d, color)
	}
	w.f(`</g>`)
}

func (w *svgWriter) line(r0, r1, a, width float64, color string, opacity float64, extra string) {
	x1, y1 := polar(r0, a)
	x2, y2 := polar(r1, a)
	w.f(`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-opacity="%s" stroke-width="%s"%s/>`,
		n(x1), n(y1), n(x2), n(y2), color, n(opacity), n(width), extra)
}

// RenderWheel draws the chart for a printed side of sidePt points.
func RenderWheel(c Chart, sidePt float64) Wheel {
	g := NewGeometry(c, LabelSeparation)
	w := &svgWriter{unit: sidePt / (2 * wheelExtent)}
	var labels []WheelLabel
	label := func(text, kind string, r, a float64, faint bool) {
		x, y := polar(r, a)
		labels = append(labels, WheelLabel{Text: text, Kind: kind, Faint: faint,
			X: (x + wheelExtent) / (2 * wheelExtent), Y: (y + wheelExtent) / (2 * wheelExtent)})
	}
	hair := w.pt(0.45)

	w.f(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%s %s %s %s" width="%spt" height="%spt">`,
		n(-wheelExtent), n(-wheelExtent), n(2*wheelExtent), n(2*wheelExtent), n(sidePt), n(sidePt))
	w.f(`<defs>`)
	w.f(`<radialGradient id="center" cx="0" cy="0" r="0.5" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="%s" stop-opacity="0.16"/><stop offset="1" stop-color="%s" stop-opacity="0"/></radialGradient>`, colGoldLight, colGoldLight)
	for _, b := range g.Bodies {
		l := bodyLooks[b.ID]
		w.f(`<radialGradient id="core-%s" cx="0.5" cy="0.5" r="0.5" fx="0.68" fy="0.34"><stop offset="0" stop-color="%s"/><stop offset="0.55" stop-color="%s" stop-opacity="0.92"/><stop offset="1" stop-color="%s"/></radialGradient>`, b.ID, l.light, l.light, l.deep)
		w.f(`<radialGradient id="halo-%s" cx="0.5" cy="0.5" r="0.5"><stop offset="0" stop-color="%s" stop-opacity="0.55"/><stop offset="0.3" stop-color="%s" stop-opacity="0.16"/><stop offset="1" stop-color="%s" stop-opacity="0"/></radialGradient>`, b.ID, l.glow, l.glow, l.glow)
	}
	w.f(`</defs>`)

	// Centre glow where the planet stands on the site.
	w.f(`<circle r="0.5" fill="url(#center)"/>`)

	// Zodiac band: possible signs washed, then rings, ticks, boundaries, glyphs.
	for _, s := range g.Signs {
		if s.Possible {
			w.f(`<path d="%s" fill="%s" fill-opacity="0.16"/>`, sectorPath(ringZodiacInner, ringZodiacOuter, s.Start, s.End), colGold)
		}
	}
	w.f(`<g fill="none">`)
	w.f(`<path d="%s" stroke="%s" stroke-opacity="0.5" stroke-width="%s"/>`, circlePath(ringZodiacOuter), colGold, n(w.pt(0.7)))
	w.f(`<path d="%s" stroke="%s" stroke-opacity="0.45" stroke-width="%s"/>`, circlePath(ringZodiacInner), colGold, n(hair))
	w.f(`<path d="%s" stroke="%s" stroke-opacity="0.3" stroke-width="%s"/>`, circlePath(ringBodies), colGold, n(hair))
	w.f(`<path d="%s" stroke="%s" stroke-opacity="0.28" stroke-width="%s"/>`, circlePath(ringAspects), colGold, n(hair))
	w.f(`</g>`)
	for d := 0; d < 360; d++ {
		a := longitudeAngle(float64(d), g.Reference)
		length, op := 0.012, 0.22
		switch {
		case d%10 == 0:
			length, op = 0.03, 0.5
		case d%5 == 0:
			length, op = 0.02, 0.36
		}
		w.line(ringZodiacInner, ringZodiacInner+length, a, hair, colText, op, "")
	}
	for _, s := range g.Signs {
		w.line(ringZodiacInner, ringZodiacOuter, s.Start, hair, colGold, 0.55, "")
		x, y := polar((ringZodiacInner+ringZodiacOuter)/2+0.008, s.Mid)
		op := 0.9
		w.glyphAt(signGlyphs[s.ID], x, y, 0.072, w.pt(0.6), colGoldLight, op)
	}

	// Houses (known only): cusps between the aspect circle and the zodiac.
	for _, h := range g.Houses {
		w.line(ringAspects, ringZodiacInner, h.Angle, hair, colText, 0.22, "")
		label(fmt.Sprint(h.Number), "house", ringHouseNums, h.Mid, true)
	}

	// Aspects: chords between the real angles, soft in gold, hard in silver.
	for _, a := range c.Aspects {
		var fa, ta float64
		for _, b := range g.Bodies {
			if b.ID == a.A {
				fa = b.Angle
			}
			if b.ID == a.B {
				ta = b.Angle
			}
		}
		switch a.Kind {
		case "conjunction":
			from, to := fa, ta
			if sweep(from, to) > math.Pi {
				from, to = to, from
			}
			w.f(`<path d="%s" fill="none" stroke="%s" stroke-opacity="0.9" stroke-width="%s" stroke-linecap="round"/>`, arcPath(ringAspects, from, to), colGoldLight, n(w.pt(1.6)))
		default:
			col, op, dash := colGold, 0.75, ""
			if a.Kind == "square" || a.Kind == "opposition" {
				col, op = colSilver, 0.62
			}
			if a.Kind == "sextile" {
				dash = fmt.Sprintf(` stroke-dasharray="%s %s"`, n(w.pt(2.2)), n(w.pt(1.6)))
			}
			x1, y1 := polar(ringAspects, fa)
			x2, y2 := polar(ringAspects, ta)
			w.f(`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-opacity="%s" stroke-width="%s"%s/>`, n(x1), n(y1), n(x2), n(y2), col, n(op), n(w.pt(0.6)), dash)
		}
	}

	// Axes (known): the horizon and the meridian across the wheel.
	if g.Axes != nil {
		for _, pair := range [][2]string{{"asc", "dsc"}, {"mc", "ic"}} {
			a, b := g.Axes[pair[0]], g.Axes[pair[1]]
			x1, y1 := polar(ringZodiacInner, a)
			x2, y2 := polar(ringZodiacInner, b)
			w.f(`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-opacity="0.55" stroke-width="%s"/>`, n(x1), n(y1), n(x2), n(y2), colGoldLight, n(w.pt(0.55)))
			for _, id := range pair {
				w.line(ringZodiacOuter, ringZodiacOuter+0.04, g.Axes[id], w.pt(0.8), colGoldLight, 0.9, "")
			}
		}
		for id, a := range g.Axes {
			label(strings.ToUpper(id), "axis", ringZodiacOuter+0.09, a, false)
		}
	} else {
		// 0° Aries marker at 9 o'clock (Р-D12).
		w.line(ringZodiacOuter, ringZodiacOuter+0.035, g.Signs[0].Start, w.pt(0.8), colGoldLight, 0.8, "")
	}

	// Intervals (range): the arc the body could stand on.
	for _, b := range g.Bodies {
		if b.Range == nil {
			continue
		}
		d := arcPath(ringBodies, b.Range[0], b.Range[1])
		w.f(`<path d="%s" fill="none" stroke="%s" stroke-opacity="0.22" stroke-width="%s" stroke-linecap="round"/>`, d, colGoldLight, n(w.pt(5)))
		w.f(`<path d="%s" fill="none" stroke="%s" stroke-opacity="0.95" stroke-width="%s" stroke-linecap="round"/>`, d, colGoldLight, n(w.pt(1.4)))
	}

	// Bodies: the mark on the real longitude, the glyph on its spread angle.
	px := w.pt(0.62) // CSS px of the site wheel → points on paper
	for _, b := range g.Bodies {
		l := bodyLooks[b.ID]
		x, y := polar(ringBodies, b.Angle)
		w.f(`<circle cx="%s" cy="%s" r="%s" fill="url(#halo-%s)"/>`, n(x), n(y), n(l.halo*px*0.7), b.ID)
		w.f(`<circle cx="%s" cy="%s" r="%s" fill="url(#core-%s)"/>`, n(x), n(y), n(l.core*px*0.8), b.ID)
		if b.ID == "saturn" {
			w.f(`<ellipse cx="%s" cy="%s" rx="%s" ry="%s" transform="rotate(-18 %s %s)" fill="none" stroke="%s" stroke-opacity="0.8" stroke-width="%s"/>`,
				n(x), n(y), n(l.core*px*1.6), n(l.core*px*0.5), n(x), n(y), "#f3e6c6", n(w.pt(0.4)))
		}
		gx, gy := polar(ringGlyphs, b.LabelAngle)
		if b.Displaced {
			ax, ay := polar(ringBodies+0.025, b.Angle)
			bx, by := polar(ringGlyphs-0.035, b.LabelAngle)
			w.f(`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-opacity="0.35" stroke-width="%s"/>`, n(ax), n(ay), n(bx), n(by), colText, n(hair))
		}
		w.glyphAt(bodyGlyphs[b.ID], gx, gy, 0.064, w.pt(0.7), colText, 0.95)
		if c.Mode == "known" {
			d, _ := DegreeInSign(b.ReferenceLongitude)
			label(fmt.Sprintf("%d°", d), "degree", 0.795, b.LabelAngle, true)
		}
	}
	w.f(`</svg>`)
	return Wheel{SVG: []byte(w.b.String()), Labels: labels}
}

// Starfield is a deterministic field of small stars for page backgrounds,
// seeded by the order so every copy of the PDF looks the same. No star falls
// inside keepOut (x0, y0, x1, y1 in points): a dot over a letter reads as dirt.
func Starfield(seed uint64, widthPt, heightPt float64, count int, keepOut [4]float64) []byte {
	r := rand.New(rand.NewPCG(seed, 0x6b6f736d6f73)) //nolint:gosec // decoration, not security
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%spt" height="%spt">`, n(widthPt), n(heightPt), n(widthPt), n(heightPt))
	for range count {
		x, y := r.Float64()*widthPt, r.Float64()*heightPt
		size := 0.25 + math.Pow(r.Float64(), 6)*1.1
		op := 0.18 + r.Float64()*0.5
		col := colText
		if r.Float64() < 0.18 {
			col = colGoldLight
		}
		if x > keepOut[0]-4 && x < keepOut[2]+4 && y > keepOut[1]-4 && y < keepOut[3]+4 {
			continue
		}
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" fill-opacity="%s"/>`, n(x), n(y), n(size), col, n(op))
	}
	b.WriteString(`</svg>`)
	return []byte(b.String())
}

// CoverOrbits: thin orbit lines of the hero (DESIGN_SYSTEM §3) around the
// cover title, with a few golden marks.
func CoverOrbits(widthPt, heightPt float64) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%spt" height="%spt"><g fill="none">`, n(widthPt), n(heightPt), n(widthPt), n(heightPt))
	cx, cy := widthPt*0.98, heightPt*0.5
	for i, rx := range []float64{260, 330, 410, 520} {
		ry := rx * 0.34
		op := 0.34 - float64(i)*0.06
		fmt.Fprintf(&b, `<ellipse cx="%s" cy="%s" rx="%s" ry="%s" transform="rotate(-24 %s %s)" stroke="%s" stroke-opacity="%s" stroke-width="0.45"/>`,
			n(cx), n(cy), n(rx), n(ry), n(cx), n(cy), colGoldLight, n(op))
	}
	b.WriteString(`</g>`)
	for _, m := range [][3]float64{{0.62, 0.43, 1.3}, {0.47, 0.61, 0.9}, {0.83, 0.67, 1.1}} {
		fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s" fill-opacity="0.9"/>`, n(widthPt*m[0]), n(heightPt*m[1]), n(m[2]), colGoldLight)
	}
	b.WriteString(`</svg>`)
	return []byte(b.String())
}
