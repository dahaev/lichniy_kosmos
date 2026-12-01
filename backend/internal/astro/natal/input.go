package natal

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Mode is the chart mode by birth-time accuracy (contract ChartMode).
type Mode string

// Chart modes.
const (
	Known   Mode = "known"
	Range   Mode = "range"
	Unknown Mode = "unknown"
)

// Date is a local calendar date.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// Input describes the birth data the chart is built from. Converting the
// civil birth time to an instant (nonexistent and ambiguous local times,
// ARCH §12.2) and choosing the mode (Q4-a) are the caller's job.
type Input struct {
	Mode Mode

	// Moment is the birth instant. Known: the birth moment; Range: the middle
	// of the interval. Ignored in Unknown.
	Moment time.Time

	// Uncertainty is the half-width of the Range interval: 15, 30 or 60
	// minutes. Zero in other modes.
	Uncertainty time.Duration

	// Date and Location define the Unknown interval: the whole local
	// calendar day in that zone, DST included (23- and 25-hour days).
	Date     Date
	Location *time.Location

	// Latitude (north positive) and Longitude (east positive) of the place,
	// degrees. Used for houses and angles in Known.
	Latitude, Longitude float64
}

// ErrInvalidInput marks input the chart cannot be built from.
var ErrInvalidInput = errors.New("invalid chart input")

// Supported span: the golden Horizons set and the interval estimates
// (Q4-b п. 3) cover 1900–2030. Every instant the calculation touches,
// including the ±0.01 day speed step, must lie inside it.
var (
	minDate = Date{1900, time.January, 1}
	maxDate = Date{2030, time.December, 31}
	minTime = time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)
	maxTime = time.Date(2031, time.January, 2, 0, 0, 0, 0, time.UTC)
)

// Range uncertainties allowed by ARCH §12.1 (±15/30/60 minutes).
var rangeUncertainties = map[time.Duration]bool{
	15 * time.Minute: true,
	30 * time.Minute: true,
	60 * time.Minute: true,
}

// span is the time interval the chart is computed over and its reference
// moment for the published longitudes.
type span struct {
	start, end, ref time.Time
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

// resolve validates in and returns the time span of the chart.
func (in Input) resolve() (span, error) {
	var s span
	switch in.Mode {
	case Known:
		if in.Moment.IsZero() {
			return s, invalid("known: birth moment is missing")
		}
		if err := validPlace(in.Latitude, in.Longitude); err != nil {
			return s, err
		}
		m := in.Moment.UTC()
		s = span{start: m, end: m, ref: m}
	case Range:
		if in.Moment.IsZero() {
			return s, invalid("range: birth moment is missing")
		}
		if !rangeUncertainties[in.Uncertainty] {
			return s, invalid("range: uncertainty %v is not one of 15m, 30m, 60m", in.Uncertainty)
		}
		m := in.Moment.UTC()
		s = span{start: m.Add(-in.Uncertainty), end: m.Add(in.Uncertainty), ref: m}
	case Unknown:
		var err error
		if s, err = localDay(in.Date, in.Location); err != nil {
			return s, err
		}
	default:
		return s, invalid("unknown mode %q", in.Mode)
	}
	if s.start.Before(minTime) || s.end.After(maxTime) {
		return s, invalid("birth time %s is outside the supported span %s…%s",
			s.ref.Format(time.RFC3339), minDate, maxDate)
	}
	return s, nil
}

func validPlace(lat, lon float64) error {
	if math.IsNaN(lat) || lat < -90 || lat > 90 {
		return invalid("latitude %v is outside [-90, 90]", lat)
	}
	if math.IsNaN(lon) || lon < -180 || lon > 180 {
		return invalid("longitude %v is outside [-180, 180]", lon)
	}
	return nil
}

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day) }

func (d Date) before(o Date) bool {
	if d.Year != o.Year {
		return d.Year < o.Year
	}
	if d.Month != o.Month {
		return d.Month < o.Month
	}
	return d.Day < o.Day
}

func dateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{y, m, d}
}

// localDay returns the whole local calendar day d in loc: from its first
// instant to the first instant of the next local day, with the reference at
// 12:00 local time. It does not rely on time.Date normalization for midnight,
// which is unspecified when a transition removes midnight.
func localDay(d Date, loc *time.Location) (span, error) {
	if loc == nil {
		return span{}, invalid("unknown: time zone is missing")
	}
	probe := time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC)
	if dateOf(probe) != d {
		return span{}, invalid("unknown: %s is not a calendar date", d)
	}
	if d.before(minDate) || maxDate.before(d) {
		return span{}, invalid("unknown: date %s is outside %s…%s", d, minDate, maxDate)
	}
	// Local offsets stay within ±1 day of UTC, so both day edges lie in
	// [noon UTC − 2 days, noon UTC + 2 days].
	lo, hi := probe.Add(-48*time.Hour), probe.Add(48*time.Hour)
	start := firstInstant(lo, hi, func(t time.Time) bool { return !dateOf(t.In(loc)).before(d) })
	end := firstInstant(lo, hi, func(t time.Time) bool { return d.before(dateOf(t.In(loc))) })
	if !end.After(start) || dateOf(start.In(loc)) != d {
		return span{}, invalid("unknown: date %s does not exist in %s", d, loc)
	}
	ref := time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, loc)
	if ref.Before(start) || !ref.Before(end) {
		return span{}, invalid("unknown: local noon of %s is undefined in %s", d, loc)
	}
	return span{start: start, end: end, ref: ref}, nil
}

// firstInstant finds the first instant in (lo, hi] where the monotone
// predicate becomes true, to the nanosecond.
func firstInstant(lo, hi time.Time, after func(time.Time) bool) time.Time {
	for hi.Sub(lo) > time.Nanosecond {
		mid := lo.Add(hi.Sub(lo) / 2)
		if after(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}
