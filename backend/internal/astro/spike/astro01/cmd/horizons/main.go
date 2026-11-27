// Command horizons downloads the ASTRO-01 reference data from the JPL
// Horizons API for the epochs in testdata/horizons/epochs.csv.
//
// Longitudes: geocentric (500@399) apparent ecliptic-of-date longitude and
// latitude (QUANTITIES=31), times in TT, for every epoch and, where
// speed_ref is set, also at ±1 hour for a reference rate.
// Sidereal time: local apparent sidereal time at 0°E 0°N (QUANTITIES=7),
// which equals Greenwich apparent sidereal time, for uniform and edge epochs
// interpreted as UT.
//
// Requests and response digests are written to provenance.json.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/spike/astro01"
)

const (
	apiURL    = "https://ssd.jpl.nasa.gov/api/horizons.api"
	chunk     = 60
	speedHalf = 1.0 / 24
)

type request struct {
	Target   string            `json:"target"`
	Params   map[string]string `json:"params"`
	Epochs   int               `json:"epochs"`
	SHA256   string            `json:"response_sha256"`
	Fetched  string            `json:"fetched_utc"`
	Metadata []string          `json:"metadata"`
}

type provenance struct {
	Tool     string    `json:"tool"`
	API      string    `json:"api"`
	Note     string    `json:"note"`
	Requests []request `json:"requests"`
}

var metaLine = regexp.MustCompile(`^(API VERSION|API SOURCE|Target body name|Center body name|Center geodetic|EOP file|EOP coverage|Rel\. light bend|Ephemeris /)`)

func main() {
	dir := flag.String("dir", "testdata/horizons", "data directory")
	onlySidereal := flag.Bool("sidereal-only", false, "refresh sidereal.csv only, keeping longitude requests in provenance.json")
	flag.Parse()

	epochs, err := readEpochs(filepath.Join(*dir, "epochs.csv"))
	if err != nil {
		log.Fatal(err)
	}
	prov := provenance{
		Tool: "backend/internal/astro/spike/astro01/cmd/horizons",
		API:  apiURL,
		Note: "Reference data is JPL Horizons output only; nothing here is computed by the library under test.",
	}
	client := &http.Client{Timeout: 120 * time.Second}
	ctx := context.Background()

	if *onlySidereal {
		old, err := readProvenance(filepath.Join(*dir, "provenance.json"))
		if err != nil {
			log.Fatal(err)
		}
		for _, r := range old.Requests {
			if r.Target != "GAST" {
				prov.Requests = append(prov.Requests, r)
			}
		}
	}
	for _, b := range astro01.Bodies {
		if *onlySidereal {
			break
		}
		jds := longitudeJDs(epochs)
		rows, reqs, err := fetchAll(ctx, client, b.String(), jds, map[string]string{
			"COMMAND":    "'" + b.HorizonsID() + "'",
			"CENTER":     "'500@399'",
			"TIME_TYPE":  "'TT'",
			"QUANTITIES": "'31'",
		})
		if err != nil {
			log.Fatalf("%s: %v", b, err)
		}
		prov.Requests = append(prov.Requests, reqs...)
		if err := writeCSV(filepath.Join(*dir, b.String()+".csv"), []string{"jd_tt", "ecl_lon_deg", "ecl_lat_deg"}, rows); err != nil {
			log.Fatal(err)
		}
		log.Printf("%s: %d rows", b, len(rows))
	}

	var stJDs []string
	for _, e := range epochs {
		if e.category == "uniform" || e.category == "edge" {
			stJDs = append(stJDs, e.jd)
		}
	}
	rows, reqs, err := fetchAll(ctx, client, "GAST", stJDs, map[string]string{
		"COMMAND":    "'10'",
		"CENTER":     "'coord@399'",
		"COORD_TYPE": "'GEODETIC'",
		"SITE_COORD": "'0,0,0'",
		"TIME_TYPE":  "'UT'",
		"QUANTITIES": "'7,30'",
	})
	if err != nil {
		log.Fatalf("sidereal: %v", err)
	}
	prov.Requests = append(prov.Requests, reqs...)
	if err := writeCSV(filepath.Join(*dir, "sidereal.csv"), []string{"jd_ut", "last_hours_at_0E", "delta_t_tdb_minus_ut_s"}, rows); err != nil {
		log.Fatal(err)
	}

	b, err := json.MarshalIndent(prov, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*dir, "provenance.json"), append(b, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
}

func readProvenance(path string) (provenance, error) {
	var p provenance
	b, err := os.ReadFile(path)
	if err != nil {
		return p, fmt.Errorf("read provenance: %w", err)
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("decode provenance: %w", err)
	}
	return p, nil
}

type epoch struct {
	category string
	jd       string
	speedRef bool
}

func readEpochs(path string) ([]epoch, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open epochs: %w", err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read epochs: %w", err)
	}
	out := make([]epoch, 0, len(recs))
	for _, r := range recs[1:] {
		out = append(out, epoch{category: r[1], jd: r[3], speedRef: r[4] == "true"})
	}
	return out, nil
}

func longitudeJDs(epochs []epoch) []string {
	var out []string
	for _, e := range epochs {
		out = append(out, e.jd)
		if !e.speedRef {
			continue
		}
		jd, err := strconv.ParseFloat(e.jd, 64)
		if err != nil {
			log.Fatal(err)
		}
		out = append(out,
			strconv.FormatFloat(jd-speedHalf, 'f', 8, 64),
			strconv.FormatFloat(jd+speedHalf, 'f', 8, 64))
	}
	return out
}

func fetchAll(ctx context.Context, c *http.Client, target string, jds []string, extra map[string]string) ([][]string, []request, error) {
	var rows [][]string
	var reqs []request
	for i := 0; i < len(jds); i += chunk {
		part := jds[i:min(i+chunk, len(jds))]
		params := map[string]string{
			"format":     "text",
			"OBJ_DATA":   "'NO'",
			"MAKE_EPHEM": "'YES'",
			"EPHEM_TYPE": "'OBSERVER'",
			"TLIST_TYPE": "'JD'",
			"CAL_FORMAT": "'JD'",
			"ANG_FORMAT": "'DEG'",
			"EXTRA_PREC": "'YES'",
			"CSV_FORMAT": "'YES'",
			"TLIST":      "'" + strings.Join(part, "' '") + "'",
		}
		for k, v := range extra {
			params[k] = v
		}
		body, err := get(ctx, c, params)
		if err != nil {
			return nil, nil, err
		}
		got, err := parse(body)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s chunk %d: %w", target, i/chunk, err)
		}
		if len(got) != len(part) {
			return nil, nil, fmt.Errorf("%s chunk %d: got %d rows, want %d", target, i/chunk, len(got), len(part))
		}
		rows = append(rows, got...)
		sum := sha256.Sum256(body)
		logged := make(map[string]string, len(params))
		for k, v := range params {
			if k != "TLIST" {
				logged[k] = v
			}
		}
		logged["TLIST"] = fmt.Sprintf("<%d JDs from epochs.csv>", len(part))
		reqs = append(reqs, request{
			Target: target, Params: logged, Epochs: len(part),
			SHA256: hex.EncodeToString(sum[:]), Fetched: time.Now().UTC().Format(time.RFC3339),
			Metadata: metadata(body),
		})
		time.Sleep(500 * time.Millisecond)
	}
	return rows, reqs, nil
}

func get(ctx context.Context, c *http.Client, params map[string]string) ([]byte, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("horizons request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("horizons status %d: %.300s", resp.StatusCode, body)
	}
	return body, nil
}

func parse(body []byte) ([][]string, error) {
	s := string(body)
	i, j := strings.Index(s, "$$SOE"), strings.Index(s, "$$EOE")
	if i < 0 || j < i {
		return nil, errors.New("no $$SOE/$$EOE block: " + strings.TrimSpace(s[:min(len(s), 400)]))
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(s[i+5:j]), "\n") {
		var vals []string
		for _, f := range strings.Split(line, ",") {
			f = strings.TrimSpace(f)
			if _, err := strconv.ParseFloat(f, 64); err == nil {
				vals = append(vals, f)
			}
		}
		rows = append(rows, vals)
	}
	return rows, nil
}

func metadata(body []byte) []string {
	var out []string
	for _, line := range strings.Split(string(body), "\n") {
		if metaLine.MatchString(line) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

func writeCSV(path string, header []string, rows [][]string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	if err := w.WriteAll(rows); err != nil {
		return fmt.Errorf("write rows: %w", err)
	}
	return f.Close()
}
