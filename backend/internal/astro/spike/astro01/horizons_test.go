package astro01

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	dataDir = "testdata/horizons"
	// maxErrArcsec is the ASTRO-01 pass criterion: one arcminute.
	maxErrArcsec = 60.0
	// refSpeedHalf matches cmd/horizons: reference speeds use ±1 hour.
	refSpeedHalf = 1.0 / 24
	// signMargin is the agreed sign-boundary warning margin in degrees.
	signMargin = 0.02
)

type goldenEpoch struct {
	id       int
	category string
	body     string
	jd       float64
	speedRef bool
}

func readCSV(t *testing.T, name string) [][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(dataDir, name))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return recs[1:]
}

func num(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

// jdKey matches JDs written with 8 decimals against Horizons' 9 decimals.
func jdKey(jd float64) int64 { return int64(math.Round(jd * 1e6)) }

func loadEpochs(t *testing.T) []goldenEpoch {
	t.Helper()
	var out []goldenEpoch
	for _, r := range readCSV(t, "epochs.csv") {
		id, err := strconv.Atoi(r[0])
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, goldenEpoch{id: id, category: r[1], body: r[2], jd: num(t, r[3]), speedRef: r[4] == "true"})
	}
	return out
}

func loadRef(t *testing.T, b Body) map[int64]float64 {
	t.Helper()
	ref := make(map[int64]float64)
	for _, r := range readCSV(t, b.String()+".csv") {
		ref[jdKey(num(t, r[0]))] = num(t, r[1])
	}
	return ref
}

type stats struct{ errs []float64 }

func (s *stats) add(v float64) { s.errs = append(s.errs, v) }

func (s *stats) summary() (maxV, mean, p99 float64) {
	e := slices.Clone(s.errs)
	slices.Sort(e)
	var sum float64
	for _, v := range e {
		sum += v
	}
	idx := int(math.Ceil(0.99*float64(len(e)))) - 1
	return e[len(e)-1], sum / float64(len(e)), e[idx]
}

func TestHorizonsLongitudes(t *testing.T) {
	epochs := loadEpochs(t)
	var eng Engine
	var report strings.Builder
	fmt.Fprintf(&report, "\n| Body | N | max ″ | mean ″ | p99 ″ | mean signed ″ | worst category | API sign mismatches |\n|---|---|---|---|---|---|---|---|\n")

	for _, b := range Bodies {
		ref := loadRef(t, b)
		var all stats
		var signed float64
		worstCat, worst := "", 0.0
		signMismatch, signMismatchUnwarned := 0, 0
		for _, e := range epochs {
			want, ok := ref[jdKey(e.jd)]
			if !ok {
				t.Fatalf("%s: no reference for epoch %d", b, e.id)
			}
			got, err := eng.Longitude(b, FromJDTT(e.jd))
			if err != nil {
				t.Fatal(err)
			}
			d := SignedDelta(want, got) * 3600
			all.add(math.Abs(d))
			signed += d
			if math.Abs(d) > worst {
				worst, worstCat = math.Abs(d), e.category
			}
			// Both sides follow the API rule (sign of the rounded longitude).
			// Any disagreement with JPL must be covered by the sign_boundary
			// warning, which the engine decides from its full-precision value.
			if APISign(got) != APISign(want) {
				signMismatch++
				if !NearSignBoundary(got, signMargin) {
					signMismatchUnwarned++
				}
			}
		}
		maxV, mean, p99 := all.summary()
		fmt.Fprintf(&report, "| %s | %d | %.2f | %.2f | %.2f | %+.2f | %s | %d (without sign_boundary: %d) |\n",
			b, len(all.errs), maxV, mean, p99, signed/float64(len(all.errs)), worstCat, signMismatch, signMismatchUnwarned)
		if maxV > maxErrArcsec {
			t.Errorf("%s: max error %.2f″ exceeds %.0f″", b, maxV, maxErrArcsec)
		}
		if signMismatchUnwarned > 0 {
			t.Errorf("%s: %d API sign mismatches not covered by sign_boundary (margin %.2f°)", b, signMismatchUnwarned, signMargin)
		}
	}
	t.Log(report.String())
}

func TestHorizonsSpeeds(t *testing.T) {
	epochs := loadEpochs(t)
	var eng Engine
	var report strings.Builder
	fmt.Fprintf(&report, "\n| Body | N | max |Δv| °/day | max |Δv| at stations °/day | max station timing offset, h | sign disagreements near station / elsewhere |\n|---|---|---|---|---|---|\n")

	for _, b := range Bodies {
		ref := loadRef(t, b)
		var maxAll, maxStation, maxOffsetH float64
		n, signNear, signFar := 0, 0, 0
		for _, e := range epochs {
			if !e.speedRef {
				continue
			}
			lo, okLo := ref[jdKey(e.jd-refSpeedHalf)]
			hi, okHi := ref[jdKey(e.jd+refSpeedHalf)]
			if !okLo || !okHi {
				t.Fatalf("%s: no speed reference for epoch %d", b, e.id)
			}
			want := SignedDelta(lo, hi) / (2 * refSpeedHalf)
			p, err := eng.Position(b, FromJDTT(e.jd))
			if err != nil {
				t.Fatal(err)
			}
			d := math.Abs(p.Speed - want)
			n++
			maxAll = max(maxAll, d)
			atStation := e.category == "station" && e.body == b.String()
			if atStation {
				maxStation = max(maxStation, d)
				// The epoch is the library's station (speed ≈ 0), so the
				// reference station lies about want/accel away from it. The
				// local slope comes from the smooth model: Horizons' 7-decimal
				// output is too coarse for a second difference.
				before, err := eng.Position(b, FromJDTT(e.jd-1))
				if err != nil {
					t.Fatal(err)
				}
				after, err := eng.Position(b, FromJDTT(e.jd+1))
				if err != nil {
					t.Fatal(err)
				}
				accel := (after.Speed - before.Speed) / 2
				maxOffsetH = max(maxOffsetH, math.Abs(want/accel)*24)
			}
			if (p.Speed < 0) != (want < 0) {
				if atStation {
					signNear++
				} else {
					signFar++
				}
			}
		}
		fmt.Fprintf(&report, "| %s | %d | %.2e | %.2e | %.2f | %d / %d |\n", b, n, maxAll, maxStation, maxOffsetH, signNear, signFar)
		if signFar > 0 {
			t.Errorf("%s: %d retrograde-sign disagreements away from a station", b, signFar)
		}
	}
	t.Log(report.String())
}

func TestHorizonsSiderealTime(t *testing.T) {
	var pre, post stats
	var dtPre, dtPost float64
	for _, r := range readCSV(t, "sidereal.csv") {
		jd := num(t, r[0])
		want := num(t, r[1]) * 15
		at := FromJDUT(jd)
		d := math.Abs(SignedDelta(want, SiderealTime(at))) * 3600
		libDeltaT := (at.JDTT() - at.JDUT()) * 86400
		dt := math.Abs(libDeltaT - num(t, r[2]))
		if jd < 2437684.5 { // 1962-01-01: before it Horizons UT is UT1
			pre.add(d)
			dtPre = max(dtPre, dt)
		} else {
			post.add(d)
			dtPost = max(dtPost, dt)
		}
	}
	m1, a1, _ := pre.summary()
	m2, a2, _ := post.summary()
	t.Logf("GAST vs Horizons LAST at 0°E: 1900–1961 (UT=UT1) max %.3f″ mean %.3f″ (N=%d); 1962–2030 (UT=UTC, Horizons applies UT1−UTC) max %.3f″ mean %.3f″ (N=%d)",
		m1, a1, len(pre.errs), m2, a2, len(post.errs))
	t.Logf("ΔT library (Espenak–Meeus) vs Horizons: max |diff| 1900–1961 %.2f s, 1962–2030 %.2f s", dtPre, dtPost)
	if m1 > 1 {
		t.Errorf("GAST error before 1962 %.3f″ exceeds 1″", m1)
	}
	// UT1−UTC is at most 0.9 s, i.e. 13.5″ of Earth rotation.
	if m2 > 14 {
		t.Errorf("GAST error after 1962 %.3f″ exceeds the UT1−UTC envelope", m2)
	}
}

// iau2006MeanObliquity is the IAU 2006 (Capitaine et al. 2003) polynomial,
// an independent formula for the mean obliquity in degrees.
func iau2006MeanObliquity(jdTT float64) float64 {
	t := (jdTT - j2000JD) / 36525
	asec := 84381.406 + t*(-46.836769+t*(-0.0001831+t*(0.00200340+t*(-0.000000576+t*-0.0000000434))))
	return asec / 3600
}

func TestObliquityAgainstIAU2006(t *testing.T) {
	var worst, worstJD float64
	for jd := 2415020.5; jd <= 2462867.5; jd += 10 {
		d := math.Abs(MeanObliquity(FromJDTT(jd))-iau2006MeanObliquity(jd)) * 3600
		if d > worst {
			worst, worstJD = d, jd
		}
	}
	t.Logf("mean obliquity (Vondrák 2011 in port) vs IAU 2006 polynomial, 1900–2030: max %.4f″ at JD %.1f", worst, worstJD)
	if worst > 0.5 {
		t.Errorf("mean obliquity deviates %.4f″ from IAU 2006", worst)
	}
	for jd := 2415020.5; jd <= 2462867.5; jd += 1000 {
		at := FromJDTT(jd)
		if d := math.Abs(TrueObliquity(at) - MeanObliquity(at)); d > 0.003 {
			t.Errorf("JD %.1f: nutation in obliquity %.5f° is implausible", jd, d)
		}
	}
}
