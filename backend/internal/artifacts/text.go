package artifacts

import "strings"

// Chapter is one titled chapter of the reading text.
type Chapter struct {
	Key   string
	Title string
	Text  string
}

// ReadingText renders the TXT file of an accepted reading (§14): summary,
// chapters and questions, assembled on every download and never stored.
func ReadingText(summary string, chapters []Chapter, questions []string) []byte {
	parts := []string{summary}
	for _, c := range chapters {
		parts = append(parts, c.Title+"\n\n"+c.Text)
	}
	qs := make([]string, len(questions))
	for i, q := range questions {
		qs[i] = "— " + q
	}
	parts = append(parts, "Вопросы для размышления\n\n"+strings.Join(qs, "\n"))
	return []byte(strings.Join(parts, "\n\n\n") + "\n")
}
