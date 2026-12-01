package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/ratelimit"
)

var moscow = places.Place{ID: "524901", Name: "Москва", Country: "Россия", Latitude: 55.75222, Longitude: 37.61556, TimeZone: "Europe/Moscow"}
var kazan = places.Place{ID: "551487", Name: "Казань", Region: "Республика Татарстан", Country: "Россия", Latitude: 55.78874, Longitude: 49.12214, TimeZone: "Europe/Moscow"}

type fakeDirectory struct {
	fail bool
}

func (f fakeDirectory) Search(_ context.Context, q string) ([]places.Place, error) {
	if f.fail {
		return nil, errors.New("db down")
	}
	var out []places.Place
	for _, p := range []places.Place{moscow, kazan} {
		if strings.HasPrefix(places.Normalize(p.Name), places.Normalize(q)) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f fakeDirectory) Get(_ context.Context, id string) (places.Place, error) {
	if f.fail {
		return places.Place{}, errors.New("db down")
	}
	for _, p := range []places.Place{moscow, kazan} {
		if p.ID == id {
			return p, nil
		}
	}
	return places.Place{}, places.ErrNotFound
}

func newIntakeHandler(t *testing.T, dir fakeDirectory, limit Limiter) http.Handler {
	t.Helper()
	checker, err := intake.NewChecker(dir, func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(Options{
		Logger:       discardLogger(),
		Public:       PublicConfig{Environment: "test"},
		Places:       dir,
		Profiles:     checker,
		PlaceLimit:   limit,
		ProfileLimit: limit,
	})
}

func contractRouter(t *testing.T) routers.Router {
	t.Helper()
	router, err := legacy.NewRouter(loadSpec(t))
	if err != nil {
		t.Fatalf("router: %v", err)
	}
	return router
}

// checkContract validates the recorded response against api/openapi.yaml.
func checkContract(t *testing.T, router routers.Router, req *http.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	route, pathParams, err := router.FindRoute(req)
	if err != nil {
		t.Fatalf("route %s not in contract: %v", req.URL.Path, err)
	}
	input := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: pathParams, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	if err := openapi3filter.ValidateResponse(context.Background(), input); err != nil {
		t.Errorf("response violates contract: %v\nbody: %s", err, rec.Body.String())
	}
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) Problem {
	t.Helper()
	var p Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem: %v\n%s", err, rec.Body.String())
	}
	return p
}

func TestPlacesEndpoints(t *testing.T) {
	router := contractRouter(t)
	tests := []struct {
		name     string
		dir      fakeDirectory
		path     string
		status   int
		code     string
		wantBody string
	}{
		{name: "search", path: "/api/v1/places?q=" + "%D0%BA%D0%B0%D0%B7", status: 200,
			wantBody: `{"items":[{"id":"551487","name":"Казань","region":"Республика Татарстан","country":"Россия","latitude":55.78874,"longitude":49.12214,"timezone":"Europe/Moscow"}]}`},
		{name: "empty result is a list", path: "/api/v1/places?q=zz", status: 200, wantBody: `{"items":[]}`},
		{name: "query too short after trim", path: "/api/v1/places?q=+%D0%BC+", status: 400, code: "validation_failed"},
		{name: "query missing", path: "/api/v1/places", status: 400, code: "validation_failed"},
		{name: "query too long", path: "/api/v1/places?q=" + strings.Repeat("a", 101), status: 400, code: "validation_failed"},
		{name: "store failure", dir: fakeDirectory{fail: true}, path: "/api/v1/places?q=mo", status: 500, code: "internal_error"},
		{name: "get", path: "/api/v1/places/524901", status: 200,
			wantBody: `{"id":"524901","name":"Москва","country":"Россия","latitude":55.75222,"longitude":37.61556,"timezone":"Europe/Moscow"}`},
		{name: "get unknown", path: "/api/v1/places/ru-msk", status: 404, code: "place_not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			newIntakeHandler(t, tt.dir, nil).ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body.String())
			}
			if tt.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tt.wantBody {
				t.Errorf("body = %s\nwant   %s", rec.Body.String(), tt.wantBody)
			}
			if tt.code != "" {
				if p := decodeProblem(t, rec); p.Code != tt.code || p.Detail == "" {
					t.Errorf("problem = %+v, want code %s with detail", p, tt.code)
				}
			}
			checkContract(t, router, req, rec)
		})
	}
}

const validProfile = `{"name":"  Анна ","birth_date":"1990-05-14","place_id":"524901","time":{"kind":"known","value":"14:30","source":"document","accuracy_minutes":15}}`

func TestProfileCheckEndpoint(t *testing.T) {
	router := contractRouter(t)
	tests := []struct {
		name     string
		body     string
		status   int
		code     string
		fields   []string
		wantBody string
	}{
		{name: "valid known", body: validProfile, status: 200,
			wantBody: `{"profile":{"name":"Анна","birth_date":"1990-05-14","place_id":"524901","time":{"kind":"known","value":"14:30","source":"document","accuracy_minutes":15}},` +
				`"place":{"id":"524901","name":"Москва","country":"Россия","latitude":55.75222,"longitude":37.61556,"timezone":"Europe/Moscow"}}`},
		{name: "valid known, zero accuracy", body: strings.Replace(validProfile, `"accuracy_minutes":15`, `"accuracy_minutes":0`, 1), status: 200},
		{name: "valid unknown", body: `{"name":"Анна","birth_date":"1990-05-14","place_id":"551487","time":{"kind":"unknown"}}`, status: 200,
			wantBody: `{"profile":{"name":"Анна","birth_date":"1990-05-14","place_id":"551487","time":{"kind":"unknown"}},` +
				`"place":{"id":"551487","name":"Казань","region":"Республика Татарстан","country":"Россия","latitude":55.78874,"longitude":49.12214,"timezone":"Europe/Moscow"}}`},
		{name: "not json", body: `name=Анна`, status: 400, code: "validation_failed"},
		{name: "unknown field", body: strings.Replace(validProfile, `"name"`, `"extra":1,"name"`, 1), status: 400, code: "validation_failed"},
		{name: "missing field", body: `{"name":"Анна","birth_date":"1990-05-14","time":{"kind":"unknown"}}`, status: 400, code: "validation_failed"},
		{name: "null field", body: strings.Replace(validProfile, `"place_id":"524901"`, `"place_id":null`, 1), status: 400, code: "validation_failed"},
		{name: "wrong type", body: strings.Replace(validProfile, `"accuracy_minutes":15`, `"accuracy_minutes":"15"`, 1), status: 400, code: "validation_failed"},
		{name: "unknown with time fields", body: `{"name":"Анна","birth_date":"1990-05-14","place_id":"524901","time":{"kind":"unknown","value":"12:00"}}`, status: 400, code: "validation_failed"},
		{name: "unknown kind", body: `{"name":"Анна","birth_date":"1990-05-14","place_id":"524901","time":{"kind":"maybe"}}`, status: 400, code: "validation_failed"},
		{name: "trailing data", body: validProfile + `{}`, status: 400, code: "validation_failed"},
		{name: "value errors", body: `{"name":"","birth_date":"2030-01-01","place_id":"524901","time":{"kind":"known","value":"25:00","source":"x","accuracy_minutes":45}}`,
			status: 422, code: "validation_failed", fields: []string{"name", "birth_date", "time.value", "time.source", "time.accuracy_minutes"}},
		{name: "place not found", body: strings.Replace(validProfile, `"524901"`, `"ru-msk"`, 1), status: 422, code: "place_not_found", fields: []string{"place_id"}},
		{name: "nonexistent time", body: strings.NewReplacer(`"1990-05-14"`, `"1990-03-25"`, `"14:30"`, `"02:30"`).Replace(validProfile),
			status: 422, code: "birth_time_nonexistent", fields: []string{"time.value"}},
		{name: "ambiguous time", body: strings.NewReplacer(`"1990-05-14"`, `"1990-09-30"`, `"14:30"`, `"02:30"`).Replace(validProfile),
			status: 422, code: "birth_time_ambiguous", fields: []string{"time.value"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/profile-checks", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newIntakeHandler(t, fakeDirectory{}, nil).ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body.String())
			}
			if tt.wantBody != "" && strings.TrimSpace(rec.Body.String()) != tt.wantBody {
				t.Errorf("body = %s\nwant   %s", rec.Body.String(), tt.wantBody)
			}
			if tt.code != "" {
				p := decodeProblem(t, rec)
				if p.Code != tt.code || p.Detail == "" || len(p.Fields) != len(tt.fields) {
					t.Errorf("problem = %+v, want %s with fields %v", p, tt.code, tt.fields)
				}
				for _, f := range tt.fields {
					if p.Fields[f] == "" {
						t.Errorf("field %s has no message: %v", f, p.Fields)
					}
				}
			}
			checkContract(t, router, req, rec)
		})
	}
}

func TestProfileCheckStoreFailureIsInternal(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/profile-checks", strings.NewReader(validProfile))
	newIntakeHandler(t, fakeDirectory{fail: true}, nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || decodeProblem(t, rec).Code != "internal_error" {
		t.Errorf("status = %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestIntakeRateLimit(t *testing.T) {
	router := contractRouter(t)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	h := newIntakeHandler(t, fakeDirectory{}, ratelimit.New(2, time.Minute, func() time.Time { return now }))

	call := func(remote string) (*http.Request, *httptest.ResponseRecorder) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/profile-checks", strings.NewReader(validProfile))
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return req, rec
	}
	for range 2 {
		if _, rec := call("192.0.2.1:5000"); rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}
	req, rec := call("192.0.2.1:6000")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" || decodeProblem(t, rec).Code != "rate_limited" {
		t.Fatalf("status = %d, Retry-After %q, body %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	checkContract(t, router, req, rec)
	if _, rec := call("192.0.2.2:5000"); rec.Code != http.StatusOK {
		t.Errorf("another client must not be limited, got %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.2:4000"
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.7")
	if got := clientIP(req, false); got != "10.0.0.2" {
		t.Errorf("untrusted proxy: %s", got)
	}
	if got := clientIP(req, true); got != "198.51.100.7" {
		t.Errorf("trusted proxy: %s", got)
	}
}
