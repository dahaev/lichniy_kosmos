package places

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// Entry is one place prepared for loading: the public fields plus what only
// the directory keeps (population for ranking, search terms).
type Entry struct {
	GeonameID    int64
	Name         string // Russian, or the GeoNames name when there is none
	OriginalName string
	Region       string
	CountryCode  string
	Country      string
	Latitude     float64
	Longitude    float64
	TimeZone     string
	Population   int64
	Terms        []string
}

// GeoNamesFiles are the dump files the import reads
// (https://download.geonames.org/export/dump/, CC BY 4.0).
type GeoNamesFiles struct {
	Cities         io.Reader // citiesNNN.txt or another geoname-table extract
	AlternateNames io.Reader // alternateNamesV2.txt (or alternateNames.txt)
	Admin1         io.Reader // admin1CodesASCII.txt
	Countries      io.Reader // countryInfo.txt
}

// ImportStats summarises what the import kept and skipped.
type ImportStats struct {
	Places         int
	Terms          int
	WithoutRussian int // kept under the GeoNames name
	BadTimeZone    int // skipped: zone unknown to the embedded tzdata
	Skipped        int // skipped: not a living settlement or malformed row
}

// Feature codes of places that no longer exist or are parts of a city.
var skippedFeatureCodes = map[string]bool{"PPLX": true, "PPLH": true, "PPLQ": true, "PPLW": true, "PPLCH": true}

type city struct {
	id         int64
	name       string
	ascii      string
	lat, lon   float64
	country    string
	admin1     string
	population int64
	tz         string
}

type ruName struct {
	name                       string
	preferred, short, historic bool
}

// ParseGeoNames builds directory entries from a GeoNames dump. Russian names
// come from the alternate names (isolanguage "ru"); historic Russian names
// (Ленинград, Свердловск) are searchable but never shown.
func ParseGeoNames(files GeoNamesFiles) ([]Entry, ImportStats, error) {
	var stats ImportStats

	cities, err := readCities(files.Cities, &stats)
	if err != nil {
		return nil, stats, err
	}
	admin1, err := readAdmin1(files.Admin1)
	if err != nil {
		return nil, stats, err
	}
	countries, err := readCountries(files.Countries)
	if err != nil {
		return nil, stats, err
	}

	wanted := make(map[int64]bool, len(cities)+len(admin1)+len(countries))
	for _, c := range cities {
		wanted[c.id] = true
	}
	for _, a := range admin1 {
		wanted[a.id] = true
	}
	for _, c := range countries {
		wanted[c.id] = true
	}
	names, err := readRussianNames(files.AlternateNames, wanted)
	if err != nil {
		return nil, stats, err
	}

	entries := make([]Entry, 0, len(cities))
	for _, c := range cities {
		country, ok := countries[c.country]
		if !ok {
			stats.Skipped++
			continue
		}
		display, aliases := pickRussian(names[c.id])
		if display == "" {
			display = c.name
			stats.WithoutRussian++
		}
		region := ""
		if a, ok := admin1[c.country+"."+c.admin1]; ok {
			region, _ = pickRussian(names[a.id])
			if region == "" {
				region = a.name
			}
		}
		if Normalize(region) == Normalize(display) {
			region = ""
		}
		countryName, _ := pickRussian(names[country.id])
		if countryName == "" {
			countryName = country.name
		}

		e := Entry{
			GeonameID:    c.id,
			Name:         display,
			OriginalName: c.name,
			Region:       region,
			CountryCode:  c.country,
			Country:      countryName,
			Latitude:     c.lat,
			Longitude:    c.lon,
			TimeZone:     c.tz,
			Population:   c.population,
		}
		e.Terms = terms(append([]string{display, c.name, c.ascii}, aliases...)...)
		stats.Terms += len(e.Terms)
		entries = append(entries, e)
	}
	stats.Places = len(entries)
	return entries, stats, nil
}

// pickRussian chooses the display name (preferred, then full, then any
// current name) and returns every other Russian name as a search alias.
func pickRussian(names []ruName) (string, []string) {
	best, bestRank := -1, -1
	for i, n := range names {
		if n.historic {
			continue
		}
		rank := 1
		if !n.short {
			rank = 2
		}
		if n.preferred {
			rank += 2
		}
		if rank > bestRank {
			best, bestRank = i, rank
		}
	}
	var aliases []string
	for i, n := range names {
		if i != best {
			aliases = append(aliases, n.name)
		}
	}
	if best < 0 {
		return "", aliases
	}
	return names[best].name, aliases
}

func newScanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 64<<10), 4<<20) // alternatenames columns are long
	return s
}

func readCities(r io.Reader, stats *ImportStats) ([]city, error) {
	if r == nil {
		return nil, errors.New("places: cities file is required")
	}
	var out []city
	s := newScanner(r)
	line := 0
	for s.Scan() {
		line++
		f := strings.Split(s.Text(), "\t")
		if len(f) < 18 {
			stats.Skipped++
			continue
		}
		if f[6] != "P" || skippedFeatureCodes[f[7]] {
			stats.Skipped++
			continue
		}
		id, err1 := strconv.ParseInt(f[0], 10, 64)
		lat, err2 := strconv.ParseFloat(f[4], 64)
		lon, err3 := strconv.ParseFloat(f[5], 64)
		if err := errors.Join(err1, err2, err3); err != nil || id <= 0 ||
			math.Abs(lat) > 90 || math.Abs(lon) > 180 || strings.TrimSpace(f[1]) == "" || len(f[8]) != 2 {
			stats.Skipped++
			continue
		}
		pop, _ := strconv.ParseInt(f[14], 10, 64)
		tz := strings.TrimSpace(f[17])
		if tz == "" {
			stats.BadTimeZone++
			continue
		}
		if _, err := time.LoadLocation(tz); err != nil {
			stats.BadTimeZone++
			continue
		}
		out = append(out, city{
			id: id, name: strings.TrimSpace(f[1]), ascii: f[2], lat: lat, lon: lon,
			country: f[8], admin1: f[10], population: max(pop, 0), tz: tz,
		})
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("places: read cities line %d: %w", line, err)
	}
	return out, nil
}

type named struct {
	id   int64
	name string
}

func readAdmin1(r io.Reader) (map[string]named, error) {
	out := make(map[string]named)
	if r == nil {
		return out, nil
	}
	s := newScanner(r)
	for s.Scan() {
		f := strings.Split(s.Text(), "\t")
		if len(f) < 4 {
			continue
		}
		id, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil {
			continue
		}
		out[f[0]] = named{id: id, name: f[1]}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("places: read admin1: %w", err)
	}
	return out, nil
}

func readCountries(r io.Reader) (map[string]named, error) {
	if r == nil {
		return nil, errors.New("places: countryInfo file is required")
	}
	out := make(map[string]named)
	s := newScanner(r)
	for s.Scan() {
		text := s.Text()
		if strings.HasPrefix(text, "#") {
			continue
		}
		f := strings.Split(text, "\t")
		if len(f) < 17 || len(f[0]) != 2 {
			continue
		}
		id, err := strconv.ParseInt(f[16], 10, 64)
		if err != nil {
			continue
		}
		out[f[0]] = named{id: id, name: f[4]}
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("places: read countries: %w", err)
	}
	return out, nil
}

func readRussianNames(r io.Reader, wanted map[int64]bool) (map[int64][]ruName, error) {
	if r == nil {
		return nil, errors.New("places: alternate names file is required")
	}
	out := make(map[int64][]ruName)
	s := newScanner(r)
	for s.Scan() {
		f := strings.Split(s.Text(), "\t")
		if len(f) < 8 || f[2] != "ru" {
			continue
		}
		id, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil || !wanted[id] {
			continue
		}
		name := strings.TrimSpace(f[3])
		if name == "" || f[6] == "1" { // colloquial names are neither shown nor searched
			continue
		}
		out[id] = append(out[id], ruName{name: name, preferred: f[4] == "1", short: f[5] == "1", historic: f[7] == "1"})
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("places: read alternate names: %w", err)
	}
	return out, nil
}
