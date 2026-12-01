package generation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ReadingSchemaVersion is the provider document format (§13.5).
const ReadingSchemaVersion = "reading/1"

// Word limits of an accepted text: summary, titles, chapters and questions (§13.5).
const (
	MinWords = 1800
	MaxWords = 2700
)

// SectionKeys is the fixed chapter order (contract ReadingSectionKey).
var SectionKeys = []string{"overview", "character", "emotions", "communication", "relationships", "work", "challenges", "integration"}

// ReadingDocument is the structured provider answer (§13.5). The client sees
// only summary, sections and questions; the visual concept, symbols and
// indicator references stay on the server.
type ReadingDocument struct {
	SchemaVersion string           `json:"schema_version"`
	Summary       string           `json:"summary"`
	Sections      []ReadingSection `json:"sections"`
	Questions     []string         `json:"questions"`
	VisualConcept string           `json:"visual_concept"`
	Symbols       []string         `json:"symbols"`
}

// ReadingSection is one chapter. Refs are the chart indicators it relies on:
// a body id ("moon"), an aspect ("aspect:moon:jupiter:trine"), a house
// ("house:7") or an angle ("angle:asc").
type ReadingSection struct {
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Text  string   `json:"text"`
	Refs  []string `json:"refs"`
}

// Validation failures. ErrReadingShort is the only one that allows one
// expansion call (§13.4); the others stop the step for review.
var (
	ErrReadingInvalid = errors.New("generation: reading does not match the schema")
	ErrReadingShort   = errors.New("generation: reading is shorter than the minimum")
	ErrReadingLong    = errors.New("generation: reading is longer than the maximum")
)

// uncalculated names points the chart does not compute (§13.5); the text
// must not mention them.
var uncalculated = []string{"лилит", "хирон", "лунный узел", "лунные узлы", "раху", "кету", "селена", "парс фортуны"}

// ParseReading decodes and validates a provider answer against the chart
// facts it was generated from. The document is returned with its word count.
func ParseReading(raw []byte, facts json.RawMessage) (ReadingDocument, int, error) {
	var doc ReadingDocument
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return ReadingDocument{}, 0, fmt.Errorf("%w: %w", ErrReadingInvalid, err)
	}
	known, err := Indicators(facts)
	if err != nil {
		return ReadingDocument{}, 0, err
	}
	if err := validateStructure(doc, known); err != nil {
		return ReadingDocument{}, 0, err
	}
	n := doc.WordCount()
	switch {
	case n < MinWords:
		return doc, n, fmt.Errorf("%w: %d words", ErrReadingShort, n)
	case n > MaxWords:
		return doc, n, fmt.Errorf("%w: %d words", ErrReadingLong, n)
	}
	return doc, n, nil
}

func validateStructure(doc ReadingDocument, known map[string]bool) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrReadingInvalid}, args...)...)
	}
	if doc.SchemaVersion != ReadingSchemaVersion {
		return invalid("schema_version %q", doc.SchemaVersion)
	}
	if err := plainText("summary", doc.Summary); err != nil {
		return invalid("%v", err)
	}
	if len(doc.Sections) != len(SectionKeys) {
		return invalid("%d sections", len(doc.Sections))
	}
	for i, s := range doc.Sections {
		if s.Key != SectionKeys[i] {
			return invalid("section %d is %q, want %q", i, s.Key, SectionKeys[i])
		}
		if err := plainText(s.Key+" title", s.Title); err != nil {
			return invalid("%v", err)
		}
		if err := plainText(s.Key, s.Text); err != nil {
			return invalid("%v", err)
		}
		if len(s.Refs) == 0 {
			return invalid("section %s has no indicator references", s.Key)
		}
		for _, ref := range s.Refs {
			if !known[ref] {
				return invalid("section %s references %q, not in the chart", s.Key, ref)
			}
		}
	}
	if len(doc.Questions) < 5 || len(doc.Questions) > 8 {
		return invalid("%d questions", len(doc.Questions))
	}
	for i, q := range doc.Questions {
		if err := plainText(fmt.Sprintf("question %d", i+1), q); err != nil {
			return invalid("%v", err)
		}
	}
	if err := plainText("visual_concept", doc.VisualConcept); err != nil {
		return invalid("%v", err)
	}
	if len(doc.Symbols) < 3 || len(doc.Symbols) > 5 {
		return invalid("%d symbols", len(doc.Symbols))
	}
	for _, s := range doc.Symbols {
		if strings.TrimSpace(s) == "" {
			return invalid("empty symbol")
		}
	}
	return nil
}

// plainText rejects empty strings, markup and uncalculated points.
func plainText(field, s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("%s is empty", field)
	}
	if strings.ContainsAny(s, "<>*#`") {
		return fmt.Errorf("%s contains markup", field)
	}
	lower := strings.ToLower(s)
	for _, name := range uncalculated {
		if strings.Contains(lower, name) {
			return fmt.Errorf("%s mentions an uncalculated point (%s)", field, name)
		}
	}
	return nil
}

// WordCount counts runs of Unicode letters and digits in the visible text:
// summary, chapter titles and texts, questions (§13.5).
func (d ReadingDocument) WordCount() int {
	n := CountWords(d.Summary)
	for _, s := range d.Sections {
		n += CountWords(s.Title) + CountWords(s.Text)
	}
	for _, q := range d.Questions {
		n += CountWords(q)
	}
	return n
}

// CountWords counts maximal runs of letters and digits.
func CountWords(s string) int {
	n, in := 0, false
	for _, r := range s {
		word := unicode.IsLetter(r) || unicode.IsDigit(r)
		if word && !in {
			n++
		}
		in = word
	}
	return n
}

// chartFacts is the part of the chart snapshot the validator needs.
type chartFacts struct {
	Mode   string `json:"mode"`
	Bodies []struct {
		ID string `json:"id"`
	} `json:"bodies"`
	Aspects []struct {
		A    string `json:"a"`
		B    string `json:"b"`
		Kind string `json:"kind"`
	} `json:"aspects"`
	Houses []struct {
		Number int `json:"number"`
	} `json:"houses"`
	Angles map[string]float64 `json:"angles"`
}

// Indicators lists the ids a text may reference: what the chart actually
// calculated (houses and angles only when it has them).
func Indicators(facts json.RawMessage) (map[string]bool, error) {
	var c chartFacts
	if err := json.Unmarshal(facts, &c); err != nil {
		return nil, fmt.Errorf("generation: chart facts: %w", err)
	}
	out := make(map[string]bool)
	for _, b := range c.Bodies {
		out[b.ID] = true
	}
	for _, a := range c.Aspects {
		out[AspectRef(a.A, a.B, a.Kind)] = true
	}
	for _, h := range c.Houses {
		out[fmt.Sprintf("house:%d", h.Number)] = true
	}
	for name := range c.Angles {
		out["angle:"+name] = true
	}
	return out, nil
}

// AspectRef is the reference id of an aspect.
func AspectRef(a, b, kind string) string {
	return "aspect:" + a + ":" + b + ":" + kind
}

// ClientReading is the contract Reading.
type ClientReading struct {
	SchemaVersion string          `json:"schema_version"`
	WordCount     int             `json:"word_count"`
	Summary       string          `json:"summary"`
	Sections      []ClientSection `json:"sections"`
	Questions     []string        `json:"questions"`
}

// ClientSection is the contract ReadingSection.
type ClientSection struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Client strips the server-only parts of the document.
func (d ReadingDocument) Client() ClientReading {
	out := ClientReading{SchemaVersion: d.SchemaVersion, WordCount: d.WordCount(), Summary: d.Summary, Questions: d.Questions}
	for _, s := range d.Sections {
		out.Sections = append(out.Sections, ClientSection{Key: s.Key, Title: s.Title, Text: s.Text})
	}
	return out
}
