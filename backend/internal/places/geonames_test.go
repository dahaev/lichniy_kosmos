package places

import (
	"slices"
	"testing"
)

const sampleDir = "../../testdata/geonames"

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"  Москва ":       "москва",
		"Орёл":            "орел",
		"Санкт-Петербург": "санкт петербург",
		"Ростов-на-Дону":  "ростов на дону",
		"Петропавловск–Камчатский": "петропавловск камчатский",
		"St. Petersburg":     "st petersburg",
		"Кемь  \t Беломорск": "кемь беломорск",
		"-Москва-":           "москва",
		"Нью-Йорк":           "нью йорк",
		"Vil'nyus":           "vilnyus",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTermsCoverWordStarts(t *testing.T) {
	got := terms("Санкт-Петербург", "Saint Petersburg", "Санкт-Петербург")
	want := []string{"санкт петербург", "петербург", "saint petersburg", "petersburg"}
	if !slices.Equal(got, want) {
		t.Errorf("terms = %q, want %q", got, want)
	}
}

func TestParseIDRejectsNonGeoNamesIDs(t *testing.T) {
	for _, id := range []string{"", "0", "007", "-5", "ru-msk", "1e3", "99999999999999999999"} {
		if _, ok := parseID(id); ok {
			t.Errorf("parseID(%q) accepted", id)
		}
	}
	if n, ok := parseID("524901"); !ok || n != 524901 {
		t.Errorf("parseID(524901) = %d, %v", n, ok)
	}
}

func parseSample(t *testing.T) ([]Entry, ImportStats) {
	t.Helper()
	files, closer, err := OpenDump(sampleDir)
	if err != nil {
		t.Fatalf("OpenDump: %v", err)
	}
	defer func() { _ = closer.Close() }()
	entries, stats, err := ParseGeoNames(files)
	if err != nil {
		t.Fatalf("ParseGeoNames: %v", err)
	}
	return entries, stats
}

func entryByID(t *testing.T, entries []Entry, id int64) Entry {
	t.Helper()
	for _, e := range entries {
		if e.GeonameID == id {
			return e
		}
	}
	t.Fatalf("entry %d not imported", id)
	return Entry{}
}

func TestParseGeoNamesSample(t *testing.T) {
	entries, stats := parseSample(t)

	if stats.Places != 30 || stats.BadTimeZone != 1 || stats.Skipped != 1 || stats.WithoutRussian != 1 {
		t.Errorf("stats = %+v, want 30 places, 1 bad zone, 1 skipped, 1 without Russian", stats)
	}

	spb := entryByID(t, entries, 498817)
	if spb.Name != "Санкт-Петербург" || spb.Region != "" || spb.Country != "Россия" || spb.TimeZone != "Europe/Moscow" {
		t.Errorf("Saint Petersburg = %+v", spb)
	}
	for _, term := range []string{"санкт петербург", "петербург", "ленинград", "петроград", "saint petersburg"} {
		if !slices.Contains(spb.Terms, term) {
			t.Errorf("Saint Petersburg terms %q lack %q", spb.Terms, term)
		}
	}

	moscow := entryByID(t, entries, 524901)
	if moscow.Name != "Москва" || slices.Contains(moscow.Terms, "масква") {
		t.Errorf("Moscow = %+v: colloquial names must not be searchable", moscow)
	}

	kazan := entryByID(t, entries, 551487)
	if kazan.Region != "Республика Татарстан" {
		t.Errorf("Kazan region = %q", kazan.Region)
	}

	munich := entryByID(t, entries, 2867714)
	if munich.Name != "Munich" || munich.Country != "Германия" || munich.Region != "Бавария" {
		t.Errorf("Munich = %+v: falls back to the GeoNames name, keeps Russian country and region", munich)
	}

	for _, e := range entries {
		if e.GeonameID == 1500002 || e.GeonameID == 1500003 {
			t.Errorf("entry %d (%s) must be skipped", e.GeonameID, e.OriginalName)
		}
	}
}

func TestPickRussianPrefersCurrentPreferredFullName(t *testing.T) {
	display, aliases := pickRussian([]ruName{
		{name: "Питер", short: true},
		{name: "Ленинград", historic: true, preferred: true},
		{name: "Санкт-Петербург", preferred: true},
	})
	if display != "Санкт-Петербург" || !slices.Equal(aliases, []string{"Питер", "Ленинград"}) {
		t.Errorf("pickRussian = %q, %q", display, aliases)
	}
	if display, _ := pickRussian([]ruName{{name: "Царицын", historic: true}}); display != "" {
		t.Errorf("only historic names must not be shown, got %q", display)
	}
}
