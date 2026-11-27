package astro01

import (
	"testing"

	astronomy "github.com/codermana/astronomy-go"
)

var (
	benchAt   = FromJDTT(2447893.25) // 1990-01-01 18:00 TT
	sinkF     float64
	sinkP     Position
	sinkAll10 [10]Position
)

func BenchmarkLongitude(b *testing.B) {
	var eng Engine
	for _, body := range Bodies {
		b.Run(body.String(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v, err := eng.Longitude(body, benchAt)
				if err != nil {
					b.Fatal(err)
				}
				sinkF = v
			}
		})
	}
}

func BenchmarkPosition(b *testing.B) {
	var eng Engine
	for _, body := range []Body{Sun, Moon, Mars, Pluto} {
		b.Run(body.String(), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				p, err := eng.Position(body, benchAt)
				if err != nil {
					b.Fatal(err)
				}
				sinkP = p
			}
		})
	}
}

// BenchmarkLongitudesAll10 is one chart snapshot without speeds.
func BenchmarkLongitudesAll10(b *testing.B) {
	var eng Engine
	b.ReportAllocs()
	for b.Loop() {
		for _, body := range Bodies {
			v, err := eng.Longitude(body, benchAt)
			if err != nil {
				b.Fatal(err)
			}
			sinkF = v
		}
	}
}

// BenchmarkPositionsAll10 is one chart snapshot with speeds (3 evaluations per body).
func BenchmarkPositionsAll10(b *testing.B) {
	var eng Engine
	b.ReportAllocs()
	for b.Loop() {
		p, err := eng.Positions(benchAt)
		if err != nil {
			b.Fatal(err)
		}
		sinkAll10 = p
	}
}

// BenchmarkDay24h approximates the brute-force core of a future "unknown"
// interval scan: all ten longitudes over 24 hours at the given step.
func BenchmarkDay24h(b *testing.B) {
	var eng Engine
	for _, tc := range []struct {
		name  string
		steps int
	}{{"step1min_1440x10", 1440}, {"step10min_144x10", 144}, {"step60min_24x10", 24}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for i := range tc.steps {
					at := benchAt.AddDays(float64(i) / float64(tc.steps))
					for _, body := range Bodies {
						v, err := eng.Longitude(body, at)
						if err != nil {
							b.Fatal(err)
						}
						sinkF = v
					}
				}
			}
		})
	}
}

func BenchmarkSiderealAndObliquity(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		sinkF = SiderealTime(benchAt) + TrueObliquity(benchAt)
	}
}

// BenchmarkPlutoColdCache measures the first Pluto call in a fresh process
// segment: the library integrates an ~80-year trajectory segment on demand.
func BenchmarkPlutoColdCache(b *testing.B) {
	var eng Engine
	b.ReportAllocs()
	for b.Loop() {
		astronomy.Reset()
		v, err := eng.Longitude(Pluto, benchAt)
		if err != nil {
			b.Fatal(err)
		}
		sinkF = v
	}
}
