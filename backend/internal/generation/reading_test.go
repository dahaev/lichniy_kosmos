package generation

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const factsKnown = `{"mode":"known","bodies":[{"id":"sun"},{"id":"moon"}],
	"aspects":[{"a":"sun","b":"moon","kind":"trine"}],"houses":[{"number":1},{"number":7}],"angles":{"asc":1,"mc":2}}`
const factsUnknown = `{"mode":"unknown","bodies":[{"id":"sun"},{"id":"moon"}],"aspects":[]}`

func validDoc(wordsPerSection int) ReadingDocument {
	d := ReadingDocument{SchemaVersion: ReadingSchemaVersion, Summary: "Короткое резюме карты.",
		Questions:     []string{"Первый вопрос?", "Второй вопрос?", "Третий вопрос?", "Четвёртый вопрос?", "Пятый вопрос?"},
		VisualConcept: "Планета над горизонтом.", Symbols: []string{"звезда", "река", "гора"}}
	text := strings.TrimSpace(strings.Repeat("слово ", wordsPerSection))
	for _, k := range SectionKeys {
		d.Sections = append(d.Sections, ReadingSection{Key: k, Title: "Глава", Text: text, Refs: []string{"sun"}})
	}
	return d
}

func parse(t *testing.T, d ReadingDocument, facts string) error {
	t.Helper()
	raw, _ := json.Marshal(d)
	_, _, err := ParseReading(raw, json.RawMessage(facts))
	return err
}

func TestParseReading(t *testing.T) {
	if err := parse(t, validDoc(260), factsKnown); err != nil {
		t.Fatalf("valid: %v", err)
	}
	tests := map[string]struct {
		mutate func(*ReadingDocument)
		facts  string
		want   error
	}{
		"short":             {func(d *ReadingDocument) { *d = validDoc(200) }, factsKnown, ErrReadingShort},
		"long":              {func(d *ReadingDocument) { *d = validDoc(340) }, factsKnown, ErrReadingLong},
		"seven sections":    {func(d *ReadingDocument) { d.Sections = d.Sections[:7] }, factsKnown, ErrReadingInvalid},
		"wrong order":       {func(d *ReadingDocument) { d.Sections[0].Key, d.Sections[1].Key = "character", "overview" }, factsKnown, ErrReadingInvalid},
		"four questions":    {func(d *ReadingDocument) { d.Questions = d.Questions[:4] }, factsKnown, ErrReadingInvalid},
		"two symbols":       {func(d *ReadingDocument) { d.Symbols = d.Symbols[:2] }, factsKnown, ErrReadingInvalid},
		"markup":            {func(d *ReadingDocument) { d.Sections[2].Text += " **жирный**" }, factsKnown, ErrReadingInvalid},
		"uncalculated":      {func(d *ReadingDocument) { d.Sections[3].Text += " Лилит в Деве." }, factsKnown, ErrReadingInvalid},
		"unknown body":      {func(d *ReadingDocument) { d.Sections[0].Refs = []string{"chiron"} }, factsKnown, ErrReadingInvalid},
		"house in unknown":  {func(d *ReadingDocument) { d.Sections[0].Refs = []string{"house:1"} }, factsUnknown, ErrReadingInvalid},
		"angle in unknown":  {func(d *ReadingDocument) { d.Sections[0].Refs = []string{"angle:asc"} }, factsUnknown, ErrReadingInvalid},
		"no refs":           {func(d *ReadingDocument) { d.Sections[4].Refs = nil }, factsKnown, ErrReadingInvalid},
		"wrong version":     {func(d *ReadingDocument) { d.SchemaVersion = "reading/0" }, factsKnown, ErrReadingInvalid},
		"empty summary":     {func(d *ReadingDocument) { d.Summary = " " }, factsKnown, ErrReadingInvalid},
		"absent aspect ref": {func(d *ReadingDocument) { d.Sections[0].Refs = []string{AspectRef("sun", "moon", "square")} }, factsKnown, ErrReadingInvalid},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			d := validDoc(260)
			tt.mutate(&d)
			if err := parse(t, d, tt.facts); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	d := validDoc(260)
	d.Sections[0].Refs = []string{"house:7", "angle:mc", AspectRef("sun", "moon", "trine")}
	if err := parse(t, d, factsKnown); err != nil {
		t.Errorf("known refs: %v", err)
	}
	raw := []byte(`{"schema_version":"reading/1","extra":1}`)
	if _, _, err := ParseReading(raw, json.RawMessage(factsKnown)); !errors.Is(err, ErrReadingInvalid) {
		t.Errorf("unknown field: %v", err)
	}
}

func TestCountWords(t *testing.T) {
	for s, want := range map[string]int{"": 0, "Солнце в Близнецах": 3, "11-м доме, 2026 г.": 5, "— «да» —": 1} {
		if got := CountWords(s); got != want {
			t.Errorf("CountWords(%q) = %d, want %d", s, got, want)
		}
	}
}
