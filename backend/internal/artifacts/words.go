package artifacts

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// One dictionary of chart words, the same as frontend/src/chart/chartTexts.ts
// (C-D7): names, the degree format and warnings read alike on the site and
// in the PDF.

var bodyNames = map[string]string{
	"sun": "Солнце", "moon": "Луна", "mercury": "Меркурий", "venus": "Венера", "mars": "Марс",
	"jupiter": "Юпитер", "saturn": "Сатурн", "uranus": "Уран", "neptune": "Нептун", "pluto": "Плутон",
}

var signNames = map[string]string{
	"aries": "Овен", "taurus": "Телец", "gemini": "Близнецы", "cancer": "Рак", "leo": "Лев", "virgo": "Дева",
	"libra": "Весы", "scorpio": "Скорпион", "sagittarius": "Стрелец", "capricorn": "Козерог", "aquarius": "Водолей", "pisces": "Рыбы",
}

var aspectNames = map[string]string{
	"conjunction": "соединение", "sextile": "секстиль", "square": "квадрат", "trine": "трин", "opposition": "оппозиция",
}

var monthsGenitive = []string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

func formatDegree(longitude float64) string {
	d, m := DegreeInSign(longitude)
	return fmt.Sprintf("%d°%02d′", d, m)
}

func signsPhrase(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = signNames[id]
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " или " + names[len(names)-1]
}

func warningText(w ChartWarning) string {
	switch w.Code {
	case "houses_unavailable":
		return "Для этого места дома не определяются: при такой широте система домов не строится."
	case "sign_boundary":
		name := "Одно из тел"
		if n, ok := bodyNames[w.Body]; ok {
			name = n
		}
		return name + " стоит у самой границы знака — знак может оказаться соседним."
	}
	return "Для этой карты есть уточнение. Подробности — в разборе."
}

func modeNote(c Chart) string {
	switch c.Mode {
	case "range":
		acc := "приблизительно"
		if m := c.TimeBasis.UncertaintyMinutes; m > 0 {
			acc = fmt.Sprintf("с точностью ±%d мин", m)
		}
		return "Время рождения указано " + acc + ". Положения показаны на середину интервала, без градусов; дома и асцендент не строятся."
	case "unknown":
		return "Время рождения неизвестно — дома и асцендент не строятся. Положения показаны на полдень, без градусов."
	}
	return ""
}

// formatDate turns 1984-11-05 into «5 ноября 1984».
func formatDate(iso string) string {
	var y, m, d int
	if _, err := fmt.Sscanf(iso, "%d-%d-%d", &y, &m, &d); err != nil || m < 1 || m > 12 {
		return iso
	}
	return fmt.Sprintf("%d %s %d", d, monthsGenitive[m-1], y)
}

// formatCoordinates: «55°02′ с. ш., 82°56′ в. д.».
func formatCoordinates(lat, lon float64) string {
	part := func(v float64, pos, neg string) string {
		h := pos
		if v < 0 {
			h, v = neg, -v
		}
		total := int(math.Round(v * 60))
		return fmt.Sprintf("%d°%02d′\u00a0%s", total/60, total%60, h)
	}
	return part(lat, "с.\u00a0ш.", "ю.\u00a0ш.") + ", " + part(lon, "в.\u00a0д.", "з.\u00a0д.")
}

// Russian typesetting: short words stick to the next one, a dash to the
// previous, and «т. е.»-like abbreviations stay whole, so a line never ends
// on a one-letter preposition or starts with a dash.
var (
	shortWord  = regexp.MustCompile(`(^|[\s\x{00a0}(«„—])([А-Яа-яЁёA-Za-z]{1,2}) `)
	spaceDash  = regexp.MustCompile(` ([—–])`)
	numberUnit = regexp.MustCompile(`(\d) ([А-Яа-яё°%])`)
	particles  = regexp.MustCompile(` (ли|же|бы|ль|ж|б)([\s.,;:!?»…])`)
)

// Typograph applies non-breaking spaces to plain Russian text.
func Typograph(s string) string {
	s = particles.ReplaceAllString(s, "\u00a0$1$2")
	for range 2 { // «и в доме»: two short words in a row
		s = shortWord.ReplaceAllString(s, "$1$2\u00a0")
	}
	s = spaceDash.ReplaceAllString(s, "\u00a0$1")
	s = numberUnit.ReplaceAllString(s, "$1\u00a0$2")
	return s
}
