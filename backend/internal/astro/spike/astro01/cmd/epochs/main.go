// Command epochs writes the ASTRO-01 golden epoch list.
//
// The library under test is used only to choose interesting moments (sign
// boundaries, stations, lunar perigees). Reference positions for these
// moments come exclusively from JPL Horizons (see cmd/horizons).
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"time"

	astronomy "github.com/codermana/astronomy-go"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/spike/astro01"
)

type epoch struct {
	category string
	body     string
	jdTT     float64
	speedRef bool
}

var eng astro01.Engine

func jd(t time.Time) float64 { return float64(t.UnixNano())/86400e9 + 2440587.5 }

var (
	firstJD = jd(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC))
	lastJD  = jd(time.Date(2030, 12, 31, 23, 59, 0, 0, time.UTC))
)

// start returns a deterministic, well-spread moment inside the range.
func start(k int, margin float64) float64 {
	frac := math.Mod(0.137+float64(k)*0.6180339887498949, 1)
	return firstJD + frac*(lastJD-firstJD-margin)
}

func lon(b astro01.Body, jdTT float64) float64 {
	l, err := eng.Longitude(b, astro01.FromJDTT(jdTT))
	if err != nil {
		log.Fatal(err)
	}
	return l
}

func speed(b astro01.Body, jdTT float64) float64 {
	p, err := eng.Position(b, astro01.FromJDTT(jdTT))
	if err != nil {
		log.Fatal(err)
	}
	return p.Speed
}

var scanStep = map[astro01.Body]float64{
	astro01.Sun: 1, astro01.Moon: 0.1, astro01.Mercury: 0.5, astro01.Venus: 1, astro01.Mars: 1,
	astro01.Jupiter: 4, astro01.Saturn: 4, astro01.Uranus: 8, astro01.Neptune: 8, astro01.Pluto: 8,
}

// bisect narrows [a, b] where pred(a) != pred(b) to below a millisecond.
func bisect(a, b float64, pred func(float64) bool) float64 {
	pa := pred(a)
	for b-a > 1e-8 {
		m := (a + b) / 2
		if pred(m) == pa {
			a = m
		} else {
			b = m
		}
	}
	return a
}

func signCrossing(b astro01.Body, from float64) (float64, bool) {
	h := scanStep[b]
	prev := astro01.Sign(lon(b, from))
	for t := from + h; t <= lastJD; t += h {
		cur := astro01.Sign(lon(b, t))
		if cur != prev {
			return bisect(t-h, t, func(x float64) bool { return astro01.Sign(lon(b, x)) == prev }), true
		}
		prev = cur
	}
	return 0, false
}

func station(b astro01.Body, from float64) (float64, bool) {
	h := scanStep[b]
	prev := speed(b, from) > 0
	for t := from + h; t <= lastJD; t += h {
		cur := speed(b, t) > 0
		if cur != prev {
			return bisect(t-h, t, func(x float64) bool { return (speed(b, x) > 0) == prev }), true
		}
		prev = cur
	}
	return 0, false
}

func main() {
	out := flag.String("o", "testdata/horizons/epochs.csv", "output CSV")
	flag.Parse()

	var list []epoch
	const uniform = 126
	for i := range uniform {
		t := firstJD + (lastJD-firstJD)*float64(i)/float64(uniform-1)
		list = append(list, epoch{category: "uniform", jdTT: t, speedRef: i%6 == 0})
	}
	for _, t := range []float64{firstJD, firstJD + 0.5, lastJD - 0.5, lastJD} {
		list = append(list, epoch{category: "edge", jdTT: t, speedRef: true})
	}

	k := 0
	for _, b := range astro01.Bodies {
		for range 3 {
			k++
			t, ok := signCrossing(b, start(k, 40*365))
			if !ok {
				log.Fatalf("no sign crossing for %s", b)
			}
			list = append(list, epoch{category: "sign_boundary", body: b.String(), jdTT: t, speedRef: b == astro01.Moon})
		}
	}
	for _, b := range astro01.Bodies[2:] {
		for range 3 {
			k++
			t, ok := station(b, start(k, 3*365))
			if !ok {
				log.Fatalf("no station for %s", b)
			}
			list = append(list, epoch{category: "station", body: b.String(), jdTT: t, speedRef: true})
		}
	}
	for range 12 {
		k++
		a, err := astronomy.SearchLunarApsis(astro01.FromJDTT(start(k, 60)).AstroTime())
		if err != nil {
			log.Fatal(err)
		}
		if a.Kind != astronomy.Pericenter {
			if a, err = astronomy.NextLunarApsis(a); err != nil {
				log.Fatal(err)
			}
		}
		list = append(list, epoch{category: "moon_perigee", body: "Moon", jdTT: a.Time.TT + 2451545, speedRef: true})
	}

	if err := write(*out, list); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "wrote %d epochs to %s\n", len(list), *out)
}

func write(path string, list []epoch) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write([]string{"id", "category", "body", "jd_tt", "speed_ref"}); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	for i, e := range list {
		row := []string{
			strconv.Itoa(i + 1), e.category, e.body,
			strconv.FormatFloat(e.jdTT, 'f', 8, 64), strconv.FormatBool(e.speedRef),
		}
		if err := w.Write(row); err != nil {
			return fmt.Errorf("write row: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return f.Close()
}
