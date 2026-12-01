package intake

import (
	"errors"
	"slices"
	"time"
)

// Errors of the local-time conversion (ARCHITECTURE_MVP_v2 §12.2).
var (
	// ErrNonexistentTime: the clocks jumped forward over this wall time.
	ErrNonexistentTime = errors.New("intake: local time does not exist")
	// ErrAmbiguousTime: the clocks went back and this wall time happened twice.
	ErrAmbiguousTime = errors.New("intake: local time is ambiguous")
)

// Civil date and wall-clock time as the user typed them, without a zone.
type Civil struct {
	Year, Month, Day, Hour, Minute int
}

// Instants returns every instant at which the wall clock in loc showed c:
// none inside a forward transition, two inside a backward one, otherwise
// one. Plain time.Date is not enough: it silently shifts such times.
func Instants(c Civil, loc *time.Location) []time.Time {
	// The wall time read as if it were UTC; real instants are wall − offset.
	wall := time.Date(c.Year, time.Month(c.Month), c.Day, c.Hour, c.Minute, 0, 0, time.UTC)

	// Every offset the zone can have at that wall time is in force within a
	// day of it (zones never move more than a day, transitions are far apart).
	var offsets []int
	for _, probe := range []time.Duration{-26 * time.Hour, 0, 26 * time.Hour} {
		_, off := wall.Add(probe).In(loc).Zone()
		offsets = appendUnique(offsets, off)
	}

	var out []time.Time
	for _, off := range offsets {
		u := wall.Add(-time.Duration(off) * time.Second)
		if _, actual := u.In(loc).Zone(); actual == off {
			out = appendUniqueTime(out, u)
		}
	}
	if len(out) == 2 && out[1].Before(out[0]) {
		out[0], out[1] = out[1], out[0]
	}
	return out
}

// Resolve converts a wall time in loc to the single instant it denotes.
func Resolve(c Civil, loc *time.Location) (time.Time, error) {
	switch got := Instants(c, loc); len(got) {
	case 0:
		return time.Time{}, ErrNonexistentTime
	case 1:
		return got[0].In(loc), nil
	default:
		return time.Time{}, ErrAmbiguousTime
	}
}

// DayExists reports whether the local calendar day happened in loc at all
// (Samoa skipped 30.12.2011).
func DayExists(year, month, day int, loc *time.Location) bool {
	for _, hm := range [][2]int{{0, 0}, {12, 0}, {23, 59}} {
		if len(Instants(Civil{year, month, day, hm[0], hm[1]}, loc)) > 0 {
			return true
		}
	}
	return false
}

func appendUnique(s []int, v int) []int {
	if slices.Contains(s, v) {
		return s
	}
	return append(s, v)
}

func appendUniqueTime(s []time.Time, v time.Time) []time.Time {
	for _, x := range s {
		if x.Equal(v) {
			return s
		}
	}
	return append(s, v)
}
