package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/artifacts"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation/providers/mock"
)

// pdfSample is a synthetic owner of a golden chart: the chart is real
// (testdata/charts, inputs of internal/astro/natal/golden_test.go), the text and the illustration come from MockProvider.
type pdfSample struct {
	chart, out                    string
	name, date, timeKind, timeVal string
	accuracy                      int
	place, region, country, zone  string
	lat, lon                      float64
}

var pdfSamples = []pdfSample{
	{chart: "known_moscow_1990.json", out: "atlas-known-moscow.pdf", name: "Алиса", date: "1990-06-15", timeKind: "known", timeVal: "09:30",
		place: "Москва", region: "Москва", country: "Россия", zone: "Europe/Moscow", lat: 55.7558, lon: 37.6173},
	{chart: "range60_novosibirsk_1984.json", out: "atlas-range-novosibirsk.pdf", name: "Тимофей", date: "1984-02-29", timeKind: "known", timeVal: "15:45", accuracy: 60,
		place: "Новосибирск", region: "Новосибирская область", country: "Россия", zone: "Asia/Novosibirsk", lat: 55.0415, lon: 82.9346},
	{chart: "unknown_moscow_1966.json", out: "atlas-unknown-moscow.pdf", name: "Вероника", date: "1966-10-30", timeKind: "unknown",
		place: "Москва", region: "Москва", country: "Россия", zone: "Europe/Moscow", lat: 55.7558, lon: 37.6173},
}

// TestPDFSamples renders the atlas samples for visual acceptance:
//
//	COSMOS_PDF_SAMPLES=../docs/reports/pdf-samples go test ./internal/app -run TestPDFSamples
func TestPDFSamples(t *testing.T) {
	dir := os.Getenv("COSMOS_PDF_SAMPLES")
	if dir == "" {
		t.Skip("COSMOS_PDF_SAMPLES is not set")
	}
	r := artifacts.NewPDFRenderer(os.Getenv("COSMOS_TYPST_BIN"), 2)
	if err := r.Available(); err != nil {
		t.Skip(err)
	}
	p, err := mock.New(mock.Config{Scenario: mock.ScenarioSuccess})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, s := range pdfSamples {
		t.Run(s.out, func(t *testing.T) {
			chart, err := os.ReadFile(filepath.Join("..", "..", "testdata", "charts", s.chart))
			if err != nil {
				t.Fatal(err)
			}
			in := sampleInput(t, p, chart, s)
			pdf, err := r.RenderPDF(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, s.out), pdf, 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func sampleInput(t *testing.T, p *mock.Provider, chart []byte, s pdfSample) artifacts.PDFInput {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(chart, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "time_basis")
	facts, _ := json.Marshal(m)
	ctx := context.Background()
	raw, err := p.Generate(ctx, generation.Request{Purpose: generation.PurposeReading, Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := generation.ParseReading(raw, facts)
	if err != nil {
		t.Fatal(err)
	}
	png, err := p.Generate(ctx, generation.Request{Purpose: generation.PurposeIllustration, VisualConcept: doc.VisualConcept})
	if err != nil {
		t.Fatal(err)
	}
	in := artifacts.PDFInput{
		OrderID: "sample-" + s.out, CreatedAt: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		Name: s.name, BirthDate: s.date, TimeKind: s.timeKind, TimeValue: s.timeVal, AccuracyMinutes: s.accuracy,
		PlaceName: s.place, PlaceRegion: s.region, PlaceCountry: s.country, Latitude: s.lat, Longitude: s.lon, TimeZone: s.zone,
		Chart: chart, Summary: doc.Summary, Questions: doc.Questions, Illustration: png,
	}
	for _, c := range doc.Sections {
		in.Chapters = append(in.Chapters, artifacts.Chapter{Key: c.Key, Title: c.Title, Text: c.Text})
	}
	return in
}
