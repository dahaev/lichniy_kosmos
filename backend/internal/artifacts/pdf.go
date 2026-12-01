package artifacts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// PDF of the personal atlas (ARCH §14, Q6): a Typst template in the
// repository, rendered by the Typst CLI in a subprocess with the site's
// fonts (OFL) and no system fonts, so the output depends only on the inputs
// and the template version.

// PDFTemplateVersion is part of the cache key: bump it on any change of the
// template, the fonts or the data the template receives.
const PDFTemplateVersion = "atlas/1"

//go:embed pdf/atlas.typ pdf/fonts/*.ttf
var pdfFiles embed.FS

// ErrTypstMissing: the Typst binary is not installed or not configured.
var ErrTypstMissing = errors.New("artifacts: typst is not available")

// PDFInput is everything the atlas shows. results assembles it from the
// order snapshot and the accepted materials; artifacts knows nothing about
// orders or generation.
type PDFInput struct {
	OrderID   string
	CreatedAt time.Time

	Name      string
	BirthDate string // YYYY-MM-DD
	// TimeKind is known or unknown; TimeValue (HH:MM) and AccuracyMinutes for known.
	TimeKind        string
	TimeValue       string
	AccuracyMinutes int
	PlaceName       string
	PlaceRegion     string
	PlaceCountry    string
	Latitude        float64
	Longitude       float64
	TimeZone        string

	Chart        []byte // contract Chart JSON
	Summary      string
	Chapters     []Chapter
	Questions    []string
	Illustration []byte // PNG
}

// Hash is the cache key of the inputs (with the template version).
func (in PDFInput) Hash() string {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode(struct {
		V string
		I PDFInput
	}{PDFTemplateVersion, in})
	return fmt.Sprintf("%x", h.Sum(nil))
}

// PDFRenderer runs Typst.
type PDFRenderer struct {
	bin     string
	timeout time.Duration
	// slots bounds concurrent Typst processes.
	slots chan struct{}
}

// NewPDFRenderer returns a renderer using the Typst binary bin ("typst" by
// default, looked up in PATH).
func NewPDFRenderer(bin string, concurrency int) *PDFRenderer {
	if bin == "" {
		bin = "typst"
	}
	if concurrency < 1 {
		concurrency = 1
	}
	return &PDFRenderer{bin: bin, timeout: 90 * time.Second, slots: make(chan struct{}, concurrency)}
}

// Available reports whether the Typst binary can be found.
func (r *PDFRenderer) Available() error {
	if _, err := exec.LookPath(r.bin); err != nil {
		return fmt.Errorf("%w: %w", ErrTypstMissing, err)
	}
	return nil
}

// Page geometry shared with the template (A4, points).
// mm converts millimetres to points.
func mm(v float64) float64 { return v * 72 / 25.4 }

var textArea = [4]float64{mm(24), mm(20), pageW - mm(24), pageH - mm(14)}

const (
	pageW = 595.276
	pageH = 841.89
	// textArea: the type area of a text page (margins of atlas.typ), kept free of stars.
	// wheelSide is the printed side of the wheel on the chart page.
	wheelSide = 440.0
)

type pdfData struct {
	TemplateVersion string       `json:"template_version"`
	Name            string       `json:"name"`
	Created         string       `json:"created"`
	Birth           pdfBirth     `json:"birth"`
	Mode            string       `json:"mode"`
	ModeNote        string       `json:"mode_note"`
	Warnings        []string     `json:"warnings"`
	ChartTitle      string       `json:"chart_title"`
	Bodies          []pdfBody    `json:"bodies"`
	Aspects         []pdfAspect  `json:"aspects"`
	Angles          []pdfAngle   `json:"angles"`
	Houses          []pdfHouse   `json:"houses"`
	WheelLabels     []WheelLabel `json:"wheel_labels"`
	Summary         string       `json:"summary"`
	Chapters        []pdfChapter `json:"chapters"`
	Questions       []string     `json:"questions"`
}

type pdfBirth struct {
	Date   string `json:"date"`
	Time   string `json:"time"`
	Place  string `json:"place"`
	Region string `json:"region"`
	Coords string `json:"coords"`
	Zone   string `json:"zone"`
}

type pdfBody struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Sign       string `json:"sign"`
	SignID     string `json:"sign_id"`
	Degree     string `json:"degree"`
	Retrograde string `json:"retrograde"`
}

type pdfAspect struct {
	A    string `json:"A"`
	B    string `json:"B"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	Text string `json:"text"`
	Orb  string `json:"orb"`
	Tone string `json:"tone"`
}

type pdfAngle struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type pdfHouse struct {
	Number int    `json:"number"`
	Value  string `json:"value"`
}

type pdfChapter struct {
	Number     string   `json:"number"`
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Paragraphs []string `json:"paragraphs"`
}

func positionOf(sign float64) (signID, degree string) {
	idx := int(sign/30) % 12
	return SignIDs[idx], formatDegree(sign)
}

func (in PDFInput) data(c Chart, w Wheel) pdfData {
	d := pdfData{
		TemplateVersion: PDFTemplateVersion,
		Name:            in.Name,
		Created:         formatDate(in.CreatedAt.UTC().Format("2006-01-02")),
		Mode:            c.Mode,
		ModeNote:        Typograph(modeNote(c)),
		WheelLabels:     w.Labels,
		Summary:         Typograph(in.Summary),
		Questions:       make([]string, len(in.Questions)),
		// Empty lists, never null: the template iterates them.
		Warnings: []string{}, Bodies: []pdfBody{}, Aspects: []pdfAspect{}, Angles: []pdfAngle{},
		Houses: []pdfHouse{}, Chapters: []pdfChapter{},
	}
	if d.WheelLabels == nil {
		d.WheelLabels = []WheelLabel{}
	}
	d.Birth = pdfBirth{Date: formatDate(in.BirthDate), Place: in.PlaceName, Coords: formatCoordinates(in.Latitude, in.Longitude), Zone: in.TimeZone}
	region := []string{}
	if in.PlaceRegion != "" && in.PlaceRegion != in.PlaceName {
		region = append(region, in.PlaceRegion)
	}
	if in.PlaceCountry != "" {
		region = append(region, in.PlaceCountry)
	}
	d.Birth.Region = strings.Join(region, ", ")
	switch {
	case in.TimeKind != "known" || c.Mode == "unknown":
		d.Birth.Time = "время неизвестно"
	case in.AccuracyMinutes > 0:
		d.Birth.Time = fmt.Sprintf("%s ± %d мин", in.TimeValue, in.AccuracyMinutes)
	default:
		d.Birth.Time = in.TimeValue
	}
	d.ChartTitle = "Небо в момент рождения"
	if c.Mode == "unknown" {
		d.ChartTitle = "Небо в день рождения"
	}

	for _, wr := range c.Warnings {
		d.Warnings = append(d.Warnings, Typograph(warningText(wr)))
	}
	for _, id := range BodyIDs {
		b := c.Body(id)
		pb := pdfBody{ID: id, Name: bodyNames[id], SignID: b.Sign}
		if c.Mode == "known" {
			pb.Sign = signNames[b.Sign]
			pb.Degree = formatDegree(b.ReferenceLongitude)
		} else {
			pb.Sign = signsPhrase(b.PossibleSigns)
		}
		switch {
		case b.Retrograde == nil:
			pb.Retrograde = "не определено"
		case *b.Retrograde:
			pb.Retrograde = "ретроградно"
		}
		d.Bodies = append(d.Bodies, pb)
	}
	for _, a := range c.Aspects {
		pa := pdfAspect{A: a.A, B: a.B, Kind: a.Kind, Name: aspectNames[a.Kind],
			Text: bodyNames[a.A] + " — " + bodyNames[a.B]}
		switch a.Kind {
		case "trine", "sextile":
			pa.Tone = "soft"
		case "square", "opposition":
			pa.Tone = "hard"
		default:
			pa.Tone = "fusion"
		}
		if c.Mode == "known" {
			pa.Orb = strings.Replace(strconv.FormatFloat(a.Orb, 'f', 1, 64), ".", ",", 1) + "°"
		}
		d.Aspects = append(d.Aspects, pa)
	}
	if c.Mode == "known" && c.Angles != nil {
		for _, a := range []struct {
			code, name string
			lon        float64
		}{{"ASC", "Асцендент", c.Angles.ASC}, {"MC", "Середина неба", c.Angles.MC}, {"DSC", "Десцендент", c.Angles.DSC}, {"IC", "Глубина неба", c.Angles.IC}} {
			sign, deg := positionOf(a.lon)
			d.Angles = append(d.Angles, pdfAngle{Code: a.code, Name: a.name, Value: signNames[sign] + ", " + deg})
		}
		for _, h := range c.Houses {
			sign, deg := positionOf(h.Longitude)
			d.Houses = append(d.Houses, pdfHouse{Number: h.Number, Value: signNames[sign] + " " + deg})
		}
	}
	for i, q := range in.Questions {
		d.Questions[i] = Typograph(q)
	}
	for i, ch := range in.Chapters {
		pc := pdfChapter{Number: fmt.Sprintf("%02d", i+1), Key: ch.Key, Title: Typograph(ch.Title)}
		for _, p := range strings.Split(ch.Text, "\n\n") {
			if p = strings.TrimSpace(p); p != "" {
				pc.Paragraphs = append(pc.Paragraphs, Typograph(p))
			}
		}
		d.Chapters = append(d.Chapters, pc)
	}
	return d
}

// RenderPDF builds the atlas.
func (r *PDFRenderer) RenderPDF(ctx context.Context, in PDFInput) ([]byte, error) {
	if err := r.Available(); err != nil {
		return nil, err
	}
	c, err := ParseChart(in.Chart)
	if err != nil {
		return nil, err
	}
	if len(in.Illustration) == 0 || len(in.Chapters) == 0 {
		return nil, errors.New("artifacts: pdf input is incomplete")
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	dir, err := os.MkdirTemp("", "cosmos-pdf-*")
	if err != nil {
		return nil, fmt.Errorf("artifacts: pdf workdir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	wheel := RenderWheel(c, wheelSide)
	data, err := json.Marshal(in.data(c, wheel))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(in.OrderID))
	seed := binary.BigEndian.Uint64(sum[:8])
	files := map[string][]byte{
		"data.json":        data,
		"wheel.svg":        wheel.SVG,
		"illustration.png": in.Illustration,
		"stars.svg":        Starfield(seed, pageW, pageH, 300, textArea),
		"stars-dense.svg":  Starfield(seed+1, pageW, pageH, 560, [4]float64{mm(24), mm(186), pageW - mm(24), pageH - mm(16)}),
		"stars-cover.svg":  Starfield(seed+2, pageW, pageH, 420, [4]float64{mm(20), pageH * 0.7, pageW - mm(20), pageH - mm(18)}),
		"orbits.svg":       CoverOrbits(pageW, pageH),
	}
	glyphSVG := func(g glyph, color string) []byte {
		var b strings.Builder
		b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><g fill="none" stroke="` + color + `" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round">`)
		for _, d := range g.strokes {
			b.WriteString(`<path d="` + d + `"/>`)
		}
		for _, d := range g.fills {
			b.WriteString(`<path d="` + d + `" fill="` + color + `" stroke="none"/>`)
		}
		b.WriteString(`</g></svg>`)
		return []byte(b.String())
	}
	for id, g := range bodyGlyphs {
		files["glyphs/"+id+".svg"] = glyphSVG(g, colText)
	}
	for id, g := range signGlyphs {
		files["glyphs/"+id+".svg"] = glyphSVG(g, colGoldLight)
	}
	err = fs.WalkDir(pdfFiles, "pdf", func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := pdfFiles.ReadFile(path)
		files[strings.TrimPrefix(path, "pdf/")] = b
		return err
	})
	if err != nil {
		return nil, err
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	out := filepath.Join(dir, "atlas.pdf")
	cmd := exec.CommandContext(ctx, r.bin, "compile", //nolint:gosec // the binary comes from server config; every path is our temp dir
		"--root", dir,
		"--font-path", filepath.Join(dir, "fonts"),
		"--ignore-system-fonts",
		"--creation-timestamp", strconv.FormatInt(in.CreatedAt.Unix(), 10),
		filepath.Join(dir, "atlas.typ"), out)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stderr.String()
		if len(msg) > 2000 {
			msg = msg[:2000]
		}
		return nil, fmt.Errorf("artifacts: typst: %w: %s", err, msg)
	}
	return os.ReadFile(out) //nolint:gosec // our own temp dir
}
