// Package places owns the place directory: the GeoNames import, prefix
// search and resolution of a place id to coordinates and an IANA time zone.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package places

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ErrNotFound means the id names no place in the directory.
var ErrNotFound = errors.New("places: place not found")

// SearchLimit is the most places one search returns (contract PlaceList).
const SearchLimit = 20

// Place is one directory entry as clients see it. Coordinates and time zone
// always come from here, never from the client.
type Place struct {
	ID        string
	Name      string // Russian name
	Region    string // first-level division in Russian; empty when absent or equal to Name
	Country   string // Russian country name
	Latitude  float64
	Longitude float64
	TimeZone  string // IANA name
}

// Location loads the place's IANA zone. The binary embeds tzdata, so a zone
// accepted by the importer always loads.
func (p Place) Location() (*time.Location, error) {
	return time.LoadLocation(p.TimeZone)
}

// parseID maps the public id to the GeoNames id; anything else is unknown.
func parseID(id string) (int64, bool) {
	if id == "" || id[0] == '0' || len(id) > 18 {
		return 0, false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// Normalize folds a name or query for matching: lower case, ё → е, hyphens
// and dashes as spaces, apostrophes and dots dropped, spaces collapsed. The
// frontend mock applies the same folding (frontend/src/mocks/places.ts).
func Normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r == 'ё':
			r = 'е'
		case r == '-' || r == '‐' || r == '‑' || r == '–' || r == '—' || unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		case r == '\'' || r == '’' || r == 'ʼ' || r == '`' || r == '.' || unicode.IsControl(r):
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// terms returns every searchable form of the names: each normalised name and
// each of its word-start suffixes, without duplicates.
func terms(names ...string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(t string) {
		if t == "" {
			return
		}
		if _, ok := seen[t]; ok {
			return
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	for _, name := range names {
		n := Normalize(name)
		add(n)
		for i := 0; i < len(n); i++ {
			if n[i] == ' ' {
				add(n[i+1:])
			}
		}
	}
	return out
}
