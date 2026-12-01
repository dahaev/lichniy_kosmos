package intake

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata" // the production binary embeds tzdata too (ARCH §12.2)
)

func mustLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%s): %v", name, err)
	}
	return loc
}

// Historical transitions are the point: Soviet summer time (1981–1990),
// the 2011 switch to permanent summer time and the 2014 return.
func TestResolveHistoricalTransitions(t *testing.T) {
	moscow := mustLoad(t, "Europe/Moscow")
	samara := mustLoad(t, "Europe/Samara")
	berlin := mustLoad(t, "Europe/Berlin")
	newYork := mustLoad(t, "America/New_York")

	tests := []struct {
		name    string
		loc     *time.Location
		civil   Civil
		wantErr error
		wantUTC string // RFC 3339 instant when resolvable
	}{
		{name: "ordinary Moscow winter 1985", loc: moscow, civil: Civil{1985, 1, 15, 12, 0}, wantUTC: "1985-01-15T09:00:00Z"},
		{name: "Moscow summer 1985 is MSD +4", loc: moscow, civil: Civil{1985, 7, 15, 12, 0}, wantUTC: "1985-07-15T08:00:00Z"},
		{name: "first Soviet summer time 1981, gap at 00:00", loc: moscow, civil: Civil{1981, 4, 1, 0, 30}, wantErr: ErrNonexistentTime},
		{name: "spring forward 1990 gap", loc: moscow, civil: Civil{1990, 3, 25, 2, 30}, wantErr: ErrNonexistentTime},
		{name: "fall back 1990 repeats 02:30", loc: moscow, civil: Civil{1990, 9, 30, 2, 30}, wantErr: ErrAmbiguousTime},
		{name: "2011: last spring forward, no fall back", loc: moscow, civil: Civil{2011, 10, 30, 2, 30}, wantUTC: "2011-10-29T22:30:00Z"},
		{name: "2014: back to +3 at 02:00 repeats 01:30", loc: moscow, civil: Civil{2014, 10, 26, 1, 30}, wantErr: ErrAmbiguousTime},
		{name: "Moscow 2020 has no transitions", loc: moscow, civil: Civil{2020, 3, 29, 2, 30}, wantUTC: "2020-03-28T23:30:00Z"},
		{name: "Samara 2010 joined Moscow time: no gap", loc: samara, civil: Civil{2010, 3, 28, 2, 30}, wantUTC: "2010-03-27T22:30:00Z"},
		{name: "Samara 2009 spring gap", loc: samara, civil: Civil{2009, 3, 29, 2, 30}, wantErr: ErrNonexistentTime},
		{name: "Berlin 2021 fall back", loc: berlin, civil: Civil{2021, 10, 31, 2, 30}, wantErr: ErrAmbiguousTime},
		{name: "New York 2021 spring gap", loc: newYork, civil: Civil{2021, 3, 14, 2, 30}, wantErr: ErrNonexistentTime},
		{name: "minute after the gap exists", loc: newYork, civil: Civil{2021, 3, 14, 3, 0}, wantUTC: "2021-03-14T07:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(tt.civil, tt.loc)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Resolve = %v, %v; want %v", got, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if utc := got.UTC().Format(time.RFC3339); utc != tt.wantUTC {
				t.Errorf("Resolve = %s, want %s", utc, tt.wantUTC)
			}
		})
	}
}

func TestInstantsOrdersAmbiguousCandidates(t *testing.T) {
	got := Instants(Civil{2021, 10, 31, 2, 30}, mustLoad(t, "Europe/Berlin"))
	if len(got) != 2 || !got[0].Before(got[1]) || got[1].Sub(got[0]) != time.Hour {
		t.Errorf("Instants = %v, want two instants an hour apart, earlier first", got)
	}
}

func TestDayExists(t *testing.T) {
	apia := mustLoad(t, "Pacific/Apia")
	if DayExists(2011, 12, 30, apia) {
		t.Error("Samoa skipped 30.12.2011")
	}
	if !DayExists(2011, 12, 31, apia) || !DayExists(1981, 4, 1, mustLoad(t, "Europe/Moscow")) {
		t.Error("a day with a short gap still exists")
	}
}
