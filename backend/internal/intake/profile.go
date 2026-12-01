// Package intake owns the birth Profile: its value rules, normalisation and
// the check against the place directory and the local clock (§8.3, §12.2).
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package intake

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
)

// Time kinds and sources (contract BirthTime).
const (
	KindKnown   = "known"
	KindUnknown = "unknown"

	SourceDocument    = "document"
	SourceFamily      = "family"
	SourceApproximate = "approximate"
)

// Rule limits.
const (
	NameMaxRunes = 60
	MinYear      = 1900
)

// Profile is the birth form. For KindUnknown the other time fields are empty.
type Profile struct {
	Name      string
	BirthDate string // YYYY-MM-DD
	PlaceID   string
	Time      BirthTime
}

// BirthTime is the discriminated birth time.
type BirthTime struct {
	Kind            string
	Value           string // HH:MM, local
	Source          string
	AccuracyMinutes int
}

// Checked is a profile that passed every rule, with its resolved place.
type Checked struct {
	Profile Profile // normalised
	Place   places.Place
	// Birth is the instant for a known time; zero for an unknown one.
	Birth time.Time
}

// Error codes of a failed check (contract ErrorCode).
const (
	CodeValidationFailed = "validation_failed"
	CodePlaceNotFound    = "place_not_found"
	CodeNonexistentTime  = "birth_time_nonexistent"
	CodeAmbiguousTime    = "birth_time_ambiguous"
)

// ValidationError is a rule violation: a stable code, a message for the
// user and per-field messages keyed by request path.
type ValidationError struct {
	Code   string
	Detail string
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("intake: %s: %v", e.Code, e.Fields)
}

// Messages shown to the user. The MSW stand repeats them
// (frontend/src/mocks/profileChecks.ts).
const (
	msgFieldsInvalid   = "Проверь отмеченные поля."
	msgNameEmpty       = "Напиши имя — им мы подпишем карту."
	msgNameLong        = "Не длиннее 60 символов."
	msgNameControl     = "Имя не должно содержать служебных символов."
	msgDateFormat      = "Дата — в формате ГГГГ-ММ-ДД."
	msgDateMissing     = "Такой даты нет."
	msgDateEarly       = "Год — не раньше 1900."
	msgDateFuture      = "Дата не может быть позже сегодняшней."
	msgDateSkipped     = "В этом месте такого дня не было: календарь перешёл через него. Проверь дату."
	msgTimeFormat      = "Укажи время в формате 14:30."
	msgTimeSource      = "Откуда известно время?"
	msgTimeAccuracy    = "Погрешность — 0, 15, 30 или 60 минут."
	msgPlaceNotFound   = "Этого места нет в справочнике. Выбери город заново."
	msgTimeNonexistent = "В этот день часы перевели вперёд — такого времени не было. Проверь время рождения."
	msgTimeAmbiguous   = "В этот день часы перевели назад — это время было дважды."
)

// PlaceSource resolves a place id; places.Store satisfies it.
type PlaceSource interface {
	Get(ctx context.Context, id string) (places.Place, error)
}

// Checker validates profiles. It stores nothing.
type Checker struct {
	places PlaceSource
	moscow *time.Location
	now    func() time.Time
}

// NewChecker builds a checker; now is the clock (time.Now in production).
func NewChecker(src PlaceSource, now func() time.Time) (*Checker, error) {
	moscow, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return nil, fmt.Errorf("intake: load Europe/Moscow: %w", err)
	}
	return &Checker{places: src, moscow: moscow, now: now}, nil
}

var timePattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Check applies the value rules, resolves the place and checks the local
// time against clock transitions. A rule violation is a *ValidationError;
// any other error is an infrastructure failure.
func (c *Checker) Check(ctx context.Context, p Profile) (Checked, error) {
	p.Name = strings.TrimSpace(p.Name)
	fields := make(map[string]string)

	switch n := utf8.RuneCountInString(p.Name); {
	case n == 0:
		fields["name"] = msgNameEmpty
	case n > NameMaxRunes:
		fields["name"] = msgNameLong
	case strings.ContainsFunc(p.Name, isControl):
		fields["name"] = msgNameControl
	}

	date, dateMsg := c.parseDate(p.BirthDate)
	if dateMsg != "" {
		fields["birth_date"] = dateMsg
	}

	var hour, minute int
	switch p.Time.Kind {
	case KindKnown:
		if !timePattern.MatchString(p.Time.Value) {
			fields["time.value"] = msgTimeFormat
		} else {
			hour, _ = strconv.Atoi(p.Time.Value[:2])
			minute, _ = strconv.Atoi(p.Time.Value[3:])
		}
		switch p.Time.Source {
		case SourceDocument, SourceFamily, SourceApproximate:
		default:
			fields["time.source"] = msgTimeSource
		}
		switch p.Time.AccuracyMinutes {
		case 0, 15, 30, 60:
		default:
			fields["time.accuracy_minutes"] = msgTimeAccuracy
		}
	case KindUnknown:
		p.Time = BirthTime{Kind: KindUnknown}
	default:
		return Checked{}, &ValidationError{Code: CodeValidationFailed, Detail: msgFieldsInvalid}
	}

	if len(fields) > 0 {
		return Checked{}, &ValidationError{Code: CodeValidationFailed, Detail: msgFieldsInvalid, Fields: fields}
	}

	place, err := c.places.Get(ctx, p.PlaceID)
	if errors.Is(err, places.ErrNotFound) {
		return Checked{}, &ValidationError{Code: CodePlaceNotFound, Detail: msgPlaceNotFound,
			Fields: map[string]string{"place_id": msgPlaceNotFound}}
	}
	if err != nil {
		return Checked{}, err
	}
	loc, err := place.Location()
	if err != nil {
		return Checked{}, fmt.Errorf("intake: zone of place %s: %w", place.ID, err)
	}

	checked := Checked{Profile: p, Place: place}
	if p.Time.Kind == KindUnknown {
		if !DayExists(date.Year(), int(date.Month()), date.Day(), loc) {
			return Checked{}, &ValidationError{Code: CodeValidationFailed, Detail: msgDateSkipped,
				Fields: map[string]string{"birth_date": msgDateSkipped}}
		}
		return checked, nil
	}

	birth, err := Resolve(Civil{date.Year(), int(date.Month()), date.Day(), hour, minute}, loc)
	switch {
	case errors.Is(err, ErrNonexistentTime):
		return Checked{}, &ValidationError{Code: CodeNonexistentTime, Detail: msgTimeNonexistent,
			Fields: map[string]string{"time.value": msgTimeNonexistent}}
	case errors.Is(err, ErrAmbiguousTime):
		return Checked{}, &ValidationError{Code: CodeAmbiguousTime, Detail: msgTimeAmbiguous,
			Fields: map[string]string{"time.value": msgTimeAmbiguous}}
	case err != nil:
		return Checked{}, err
	}
	checked.Birth = birth
	return checked, nil
}

// parseDate checks YYYY-MM-DD, the calendar, 1900-01-01 and the current
// Moscow date (inclusive).
func (c *Checker) parseDate(s string) (time.Time, string) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, msgDateFormat
	}
	y, err1 := strconv.Atoi(s[:4])
	m, err2 := strconv.Atoi(s[5:7])
	d, err3 := strconv.Atoi(s[8:])
	if err1 != nil || err2 != nil || err3 != nil || !allDigits(s[:4]+s[5:7]+s[8:]) {
		return time.Time{}, msgDateFormat
	}
	date := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if date.Year() != y || int(date.Month()) != m || date.Day() != d {
		return time.Time{}, msgDateMissing
	}
	if y < MinYear {
		return time.Time{}, msgDateEarly
	}
	if s > c.now().In(c.moscow).Format(time.DateOnly) {
		return time.Time{}, msgDateFuture
	}
	return date, ""
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isControl(r rune) bool {
	return r < 0x20 || (r >= 0x7f && r < 0xa0) || r == 0x2028 || r == 0x2029
}
