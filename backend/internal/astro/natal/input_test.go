package natal

import (
	"errors"
	"math"
	"testing"
	"time"
	_ "time/tzdata" // the production binary embeds tzdata too (ARCH §12.2)
)

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestLocalDay(t *testing.T) {
	tests := []struct {
		name  string
		zone  string
		date  Date
		hours float64
		start string // local wall clock of the first instant
	}{
		{"plain day", "Europe/Moscow", Date{1990, time.June, 15}, 24, "00:00"},
		{"spring forward, 23 h", "America/New_York", Date{2024, time.March, 10}, 23, "00:00"},
		{"fall back, 25 h", "America/New_York", Date{2024, time.November, 3}, 25, "00:00"},
		{"Soviet DST start, 23 h", "Europe/Moscow", Date{1985, time.March, 31}, 23, "00:00"},
		{"midnight skipped, day starts 01:00", "America/Sao_Paulo", Date{2018, time.November, 4}, 23, "01:00"},
		{"midnight repeated, 25 h", "America/Sao_Paulo", Date{2019, time.February, 16}, 25, "00:00"},
		{"Kiritimati +14", "Pacific/Kiritimati", Date{2030, time.December, 31}, 24, "00:00"},
		{"earliest date", "Asia/Tokyo", Date{1900, time.January, 1}, 24, "00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc := mustZone(t, tt.zone)
			s, err := localDay(tt.date, loc)
			if err != nil {
				t.Fatal(err)
			}
			if h := s.end.Sub(s.start).Hours(); h != tt.hours {
				t.Errorf("day length %v h, want %v", h, tt.hours)
			}
			if got := s.start.In(loc).Format("15:04"); got != tt.start {
				t.Errorf("starts at %s, want %s", got, tt.start)
			}
			if dateOf(s.start.In(loc)) != tt.date || dateOf(s.end.Add(-time.Nanosecond).In(loc)) != tt.date || dateOf(s.end.In(loc)) == tt.date {
				t.Errorf("span [%v, %v) is not exactly the local day", s.start, s.end)
			}
			if got := s.ref.In(loc).Format("15:04"); got != "12:00" {
				t.Errorf("reference at %s, want 12:00", got)
			}
		})
	}
}

func TestInvalidInput(t *testing.T) {
	moment := time.Date(1990, time.June, 15, 9, 30, 0, 0, time.UTC)
	moscow := mustZone(t, "Europe/Moscow")
	tests := []struct {
		name string
		in   Input
	}{
		{"no mode", Input{Moment: moment}},
		{"bad mode", Input{Mode: "approximate", Moment: moment}},
		{"known without moment", Input{Mode: Known, Latitude: 55.75, Longitude: 37.6}},
		{"known latitude NaN", Input{Mode: Known, Moment: moment, Latitude: math.NaN()}},
		{"known latitude 91", Input{Mode: Known, Moment: moment, Latitude: 91}},
		{"known longitude -181", Input{Mode: Known, Moment: moment, Longitude: -181}},
		{"known longitude +Inf", Input{Mode: Known, Moment: moment, Longitude: math.Inf(1)}},
		{"known 1899", Input{Mode: Known, Moment: time.Date(1899, time.December, 1, 0, 0, 0, 0, time.UTC)}},
		{"known 2031", Input{Mode: Known, Moment: time.Date(2031, time.June, 1, 0, 0, 0, 0, time.UTC)}},
		{"range without uncertainty", Input{Mode: Range, Moment: moment}},
		{"range 45 minutes", Input{Mode: Range, Moment: moment, Uncertainty: 45 * time.Minute}},
		{"range negative", Input{Mode: Range, Moment: moment, Uncertainty: -15 * time.Minute}},
		{"range without moment", Input{Mode: Range, Uncertainty: 15 * time.Minute}},
		{"unknown without zone", Input{Mode: Unknown, Date: Date{1990, time.June, 15}}},
		{"unknown February 30", Input{Mode: Unknown, Date: Date{1990, time.February, 30}, Location: moscow}},
		{"unknown month 13", Input{Mode: Unknown, Date: Date{1990, 13, 1}, Location: moscow}},
		{"unknown 1899", Input{Mode: Unknown, Date: Date{1899, time.December, 31}, Location: moscow}},
		{"unknown 2031", Input{Mode: Unknown, Date: Date{2031, time.January, 1}, Location: moscow}},
		{"unknown skipped day (Samoa)", Input{Mode: Unknown, Date: Date{2011, time.December, 30}, Location: mustZone(t, "Pacific/Apia")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.in.resolve(); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("got %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestResolveSpans(t *testing.T) {
	m := time.Date(1990, time.June, 15, 13, 30, 0, 0, time.FixedZone("MSD", 4*3600))
	s, err := Input{Mode: Range, Moment: m, Uncertainty: 30 * time.Minute}.resolve()
	if err != nil {
		t.Fatal(err)
	}
	if !s.ref.Equal(m) || s.end.Sub(s.start) != time.Hour || s.ref.Sub(s.start) != 30*time.Minute || s.ref.Location() != time.UTC {
		t.Errorf("range span %+v", s)
	}
	s, err = Input{Mode: Known, Moment: m}.resolve()
	if err != nil || !s.start.Equal(m) || !s.end.Equal(m) {
		t.Errorf("known span %+v, %v", s, err)
	}
}
