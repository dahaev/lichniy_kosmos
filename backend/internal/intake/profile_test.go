package intake

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
)

type fakePlaces map[string]places.Place

func (f fakePlaces) Get(_ context.Context, id string) (places.Place, error) {
	if p, ok := f[id]; ok {
		return p, nil
	}
	return places.Place{}, places.ErrNotFound
}

var errDB = errors.New("db down")

type failingPlaces struct{}

func (failingPlaces) Get(context.Context, string) (places.Place, error) { return places.Place{}, errDB }

var testPlaces = fakePlaces{
	"524901":  {ID: "524901", Name: "Москва", Country: "Россия", Latitude: 55.75, Longitude: 37.62, TimeZone: "Europe/Moscow"},
	"4032402": {ID: "4032402", Name: "Апиа", Country: "Самоа", Latitude: -13.83, Longitude: -171.76, TimeZone: "Pacific/Apia"},
}

// 2026-12-01 23:30 UTC is already 2 December in Moscow.
var testNow = time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC)

func newTestChecker(t *testing.T, src PlaceSource) *Checker {
	t.Helper()
	c, err := NewChecker(src, func() time.Time { return testNow })
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	return c
}

func known(value, source string, accuracy int) BirthTime {
	return BirthTime{Kind: KindKnown, Value: value, Source: source, AccuracyMinutes: accuracy}
}

func valid() Profile {
	return Profile{Name: "  Анна  ", BirthDate: "1990-05-14", PlaceID: "524901", Time: known("14:30", SourceDocument, 0)}
}

func TestCheckAcceptsAndNormalises(t *testing.T) {
	got, err := newTestChecker(t, testPlaces).Check(context.Background(), valid())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got.Profile.Name != "Анна" || got.Place.Name != "Москва" {
		t.Errorf("Check = %+v", got)
	}
	if utc := got.Birth.UTC().Format(time.RFC3339); utc != "1990-05-14T10:30:00Z" {
		t.Errorf("Birth = %s, want 1990-05-14T10:30:00Z (MSD +4)", utc)
	}
}

func TestCheckUnknownTimeDropsTimeFields(t *testing.T) {
	p := valid()
	p.Time = BirthTime{Kind: KindUnknown}
	got, err := newTestChecker(t, testPlaces).Check(context.Background(), p)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got.Profile.Time != (BirthTime{Kind: KindUnknown}) || !got.Birth.IsZero() {
		t.Errorf("Check = %+v", got)
	}
}

func TestCheckRules(t *testing.T) {
	tests := []struct {
		name   string
		edit   func(*Profile)
		code   string
		fields map[string]string
	}{
		{name: "blank name", edit: func(p *Profile) { p.Name = " \t " }, code: CodeValidationFailed, fields: map[string]string{"name": msgNameEmpty}},
		{name: "61 runes", edit: func(p *Profile) { p.Name = strings.Repeat("ё", 61) }, code: CodeValidationFailed, fields: map[string]string{"name": msgNameLong}},
		{name: "control char", edit: func(p *Profile) { p.Name = "Ан\x00на" }, code: CodeValidationFailed, fields: map[string]string{"name": msgNameControl}},
		{name: "bad date format", edit: func(p *Profile) { p.BirthDate = "14.05.1990" }, code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateFormat}},
		{name: "signed date parts", edit: func(p *Profile) { p.BirthDate = "1990-+5-14" }, code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateFormat}},
		{name: "30 February", edit: func(p *Profile) { p.BirthDate = "1990-02-30" }, code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateMissing}},
		{name: "before 1900", edit: func(p *Profile) { p.BirthDate = "1899-12-31" }, code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateEarly}},
		{name: "after Moscow today", edit: func(p *Profile) { p.BirthDate = "2026-12-03" }, code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateFuture}},
		{name: "bad time", edit: func(p *Profile) { p.Time.Value = "24:00" }, code: CodeValidationFailed, fields: map[string]string{"time.value": msgTimeFormat}},
		{name: "bad source and accuracy", edit: func(p *Profile) { p.Time.Source = "astrologer"; p.Time.AccuracyMinutes = 45 }, code: CodeValidationFailed,
			fields: map[string]string{"time.source": msgTimeSource, "time.accuracy_minutes": msgTimeAccuracy}},
		{name: "unknown place", edit: func(p *Profile) { p.PlaceID = "ru-msk" }, code: CodePlaceNotFound, fields: map[string]string{"place_id": msgPlaceNotFound}},
		{name: "spring gap 1990", edit: func(p *Profile) { p.BirthDate = "1990-03-25"; p.Time.Value = "02:30" }, code: CodeNonexistentTime,
			fields: map[string]string{"time.value": msgTimeNonexistent}},
		{name: "repeated hour 1990", edit: func(p *Profile) { p.BirthDate = "1990-09-30"; p.Time.Value = "02:30" }, code: CodeAmbiguousTime,
			fields: map[string]string{"time.value": msgTimeAmbiguous}},
		{name: "skipped day, unknown time", edit: func(p *Profile) {
			p.PlaceID = "4032402"
			p.BirthDate = "2011-12-30"
			p.Time = BirthTime{Kind: KindUnknown}
		},
			code: CodeValidationFailed, fields: map[string]string{"birth_date": msgDateSkipped}},
	}
	checker := newTestChecker(t, testPlaces)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valid()
			tt.edit(&p)
			_, err := checker.Check(context.Background(), p)
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("Check error = %v, want *ValidationError", err)
			}
			if verr.Code != tt.code || !maps.Equal(verr.Fields, tt.fields) || verr.Detail == "" {
				t.Errorf("got %s %v, want %s %v", verr.Code, verr.Fields, tt.code, tt.fields)
			}
		})
	}
}

func TestCheckAcceptsBoundaryDates(t *testing.T) {
	checker := newTestChecker(t, testPlaces)
	for _, date := range []string{"1900-01-01", "2026-12-02"} {
		p := valid()
		p.BirthDate = date
		if _, err := checker.Check(context.Background(), p); err != nil {
			t.Errorf("Check(%s): %v", date, err)
		}
	}
}

func TestCheckPassesInfrastructureErrors(t *testing.T) {
	_, err := newTestChecker(t, failingPlaces{}).Check(context.Background(), valid())
	var verr *ValidationError
	if !errors.Is(err, errDB) || errors.As(err, &verr) {
		t.Errorf("Check error = %v, want the store error", err)
	}
}
