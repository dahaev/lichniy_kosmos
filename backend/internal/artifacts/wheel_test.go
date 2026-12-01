package artifacts

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/wheel golden files")

// wheelGolden is the shared fixture of the wheel geometry (SCR-06 Р-D20):
// the Go renderer writes it, frontend/src/chart/wheelGolden.spec.ts checks
// that chartGeometry.ts puts every body and glyph on the same angles.
type wheelGolden struct {
	SeparationDeg float64               `json:"separation_deg"`
	Reference     float64               `json:"reference"`
	Bodies        map[string][2]float64 `json:"bodies"` // angle, label angle (radians)
	Houses        []float64             `json:"houses,omitempty"`
	PossibleSigns []string              `json:"possible_signs"`
}

func chartFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "charts", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("charts: %v", err)
	}
	return files
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func TestWheelGolden(t *testing.T) {
	for _, f := range chartFiles(t) {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		t.Run(name, func(t *testing.T) {
			raw, _ := os.ReadFile(f)
			c, err := ParseChart(raw)
			if err != nil {
				t.Fatal(err)
			}
			g := NewGeometry(c, LabelSeparation)
			got := wheelGolden{SeparationDeg: LabelSeparation / deg, Reference: g.Reference, Bodies: map[string][2]float64{}, PossibleSigns: []string{}}
			for _, b := range g.Bodies {
				got.Bodies[b.ID] = [2]float64{round6(b.Angle), round6(b.LabelAngle)}
			}
			for _, h := range g.Houses {
				got.Houses = append(got.Houses, round6(h.Angle))
			}
			for _, s := range g.Signs {
				if s.Possible {
					got.PossibleSigns = append(got.PossibleSigns, s.ID)
				}
			}
			body, _ := json.MarshalIndent(got, "", "  ")
			path := filepath.Join("..", "..", "testdata", "wheel", name+".json")
			if *update {
				_ = os.MkdirAll(filepath.Dir(path), 0o755)
				if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("golden (run with -update): %v", err)
			}
			if !bytes.Equal(bytes.TrimSpace(want), bytes.TrimSpace(body)) {
				t.Errorf("geometry differs from %s", path)
			}
		})
	}
}

func TestGeometryRules(t *testing.T) {
	for _, f := range chartFiles(t) {
		raw, _ := os.ReadFile(f)
		c, err := ParseChart(raw)
		if err != nil {
			t.Fatal(err)
		}
		g := NewGeometry(c, LabelSeparation)
		// Р-D12: ASC at 9 o'clock in known, 0° Aries otherwise.
		if c.Mode == "known" && c.Angles != nil {
			if math.Abs(g.Axes["asc"]-math.Pi) > 1e-9 {
				t.Errorf("%s: asc at %v", f, g.Axes["asc"])
			}
		} else if math.Abs(g.Signs[0].Start-math.Pi) > 1e-9 || g.Houses != nil || g.Axes != nil {
			t.Errorf("%s: reference or houses outside known", f)
		}
		// Spread glyphs never overlap and keep the bodies' real angles intact.
		for i, a := range g.Bodies {
			if math.Abs(a.Angle-longitudeAngle(a.ReferenceLongitude, g.Reference)) > 1e-9 {
				t.Errorf("%s: %s moved", f, a.ID)
			}
			for _, b := range g.Bodies[i+1:] {
				if angularDistance(a.LabelAngle, b.LabelAngle) < LabelSeparation-1e-6 {
					t.Errorf("%s: %s and %s glyphs overlap", f, a.ID, b.ID)
				}
			}
		}
	}
}

func TestRenderWheelIsValidSVG(t *testing.T) {
	for _, f := range chartFiles(t) {
		raw, _ := os.ReadFile(f)
		c, _ := ParseChart(raw)
		w := RenderWheel(c, 440)
		dec := xml.NewDecoder(bytes.NewReader(w.SVG))
		for {
			if _, err := dec.Token(); err != nil {
				if err.Error() != "EOF" {
					t.Fatalf("%s: %v", f, err)
				}
				break
			}
		}
		houses := 0
		for _, l := range w.Labels {
			if l.X < 0 || l.X > 1 || l.Y < 0 || l.Y > 1 {
				t.Errorf("%s: label %q outside the wheel", f, l.Text)
			}
			if l.Kind == "house" {
				houses++
			}
		}
		if c.Mode == "known" && len(c.Houses) == 12 && houses != 12 || c.Mode != "known" && houses != 0 {
			t.Errorf("%s: %d house labels in %s", f, houses, c.Mode)
		}
	}
}

func TestParseChartRejectsPartialCharts(t *testing.T) {
	raw, _ := os.ReadFile(chartFiles(t)[0])
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["bodies"] = m["bodies"].([]any)[:9]
	bad, _ := json.Marshal(m)
	if _, err := ParseChart(bad); err == nil {
		t.Error("a chart without Pluto was accepted")
	}
	if _, err := ParseChart([]byte(`{`)); err == nil {
		t.Error("broken JSON was accepted")
	}
}

func TestTypograph(t *testing.T) {
	for in, want := range map[string]string{
		"и в доме":            "и\u00a0в\u00a0доме",
		"Солнце — центр":      "Солнце\u00a0— центр",
		"в 11 доме":           "в\u00a011\u00a0доме",
		"так ли это":          "так\u00a0ли\u00a0это",
		"сила, а не слабость": "сила, а\u00a0не\u00a0слабость",
	} {
		if got := Typograph(in); got != want {
			t.Errorf("Typograph(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWords(t *testing.T) {
	if got := formatDate("1984-02-29"); got != "29 февраля 1984" {
		t.Error(got)
	}
	if got := formatCoordinates(55.0415, -82.9346); got != "55°02′\u00a0с.\u00a0ш., 82°56′\u00a0з.\u00a0д." {
		t.Error(got)
	}
	if got := signsPhrase([]string{"aries", "taurus"}); got != "Овен или Телец" {
		t.Error(got)
	}
	if got := formatDegree(29.99999); got != "29°59′" {
		t.Error(got)
	}
}
