package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/ephemeris"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/natal"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/identity"
	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
	"github.com/dahaev/lichniy_kosmos/backend/internal/results"
)

// Synthetic codes of the fake registry (the format check is access's; here
// any string maps to an outcome).
const (
	codeAvailable = "LK-AVAIL"
	codeOther     = "LK-OTHER"
	codeConsumed  = "LK-SPENT"
	codeBound     = "LK-BOUND"
	codeBlocked   = "LK-BLOCK"
	codeBad       = "LK-BAD"
)

const (
	entAvailable = "0193a1b2-0000-7000-8000-00000000a001"
	entOther     = "0193a1b2-0000-7000-8000-00000000a002"
	entConsumed  = "0193a1b2-0000-7000-8000-00000000c001"
	orderSpent   = "0193a1b2-0000-7000-8000-0000000d0001"
)

type fakeAccess struct {
	mu   sync.Mutex
	ents map[string]access.Entitlement
}

func newFakeAccess() *fakeAccess {
	return &fakeAccess{ents: map[string]access.Entitlement{
		entAvailable: {ID: entAvailable, State: access.StateAvailable, Mask: "A001"},
		entOther:     {ID: entOther, State: access.StateAvailable, Mask: "A002"},
		entConsumed:  {ID: entConsumed, State: access.StateConsumed, Mask: "C001", OrderID: orderSpent},
	}}
}

func (f *fakeAccess) Login(_ context.Context, raw string) (access.Entitlement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch raw {
	case codeAvailable:
		return f.ents[entAvailable], nil
	case codeOther:
		return f.ents[entOther], nil
	case codeConsumed:
		return f.ents[entConsumed], nil
	case codeBound:
		return access.Entitlement{}, access.ErrBoundToAccount
	case codeBlocked:
		return access.Entitlement{}, access.ErrInvalid
	}
	return access.Entitlement{}, access.ErrMalformed
}

func (f *fakeAccess) Get(_ context.Context, id string) (access.Entitlement, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.ents[id]
	if !ok {
		return access.Entitlement{}, access.ErrNotFound
	}
	return e, nil
}

func (f *fakeAccess) set(e access.Entitlement) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ents[e.ID] = e
}

type fakeSessions struct {
	mu   sync.Mutex
	byTk map[string]identity.Session
	n    int
}

func (f *fakeSessions) StartCode(_ context.Context, entitlementID, replaceID string) (identity.Session, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byTk == nil {
		f.byTk = map[string]identity.Session{}
	}
	for tk, s := range f.byTk {
		if s.ID == replaceID {
			delete(f.byTk, tk)
		}
	}
	f.n++
	s := identity.Session{ID: "s" + string(rune('0'+f.n)), Kind: "code", EntitlementID: entitlementID,
		ExpiresAt: time.Now().Add(identity.CodeSessionTTL)}
	tk := "token-" + s.ID
	f.byTk[tk] = s
	return s, tk, nil
}

func (f *fakeSessions) Resolve(_ context.Context, token string) (identity.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.byTk[token]
	if !ok {
		return identity.Session{}, identity.ErrNoSession
	}
	return s, nil
}

type fakeOrders struct {
	err     error
	created orders.Created
	got     orders.CreateRequest
}

func (f *fakeOrders) Create(_ context.Context, req orders.CreateRequest) (orders.Created, error) {
	f.got = req
	return f.created, f.err
}

type fakeViewer struct {
	view    results.OrderView
	reading *results.Reading
	files   map[string]results.File
}

func (f fakeViewer) Reading(ctx context.Context, orderID, entitlementID string) (results.Reading, error) {
	if _, err := f.Order(ctx, orderID, entitlementID); err != nil {
		return results.Reading{}, err
	}
	if f.reading == nil {
		return results.Reading{}, results.ErrReadingNotReady
	}
	return *f.reading, nil
}

func (f fakeViewer) File(ctx context.Context, orderID, entitlementID, kind string) (results.File, error) {
	if _, err := f.Order(ctx, orderID, entitlementID); err != nil {
		return results.File{}, err
	}
	file, ok := f.files[kind]
	if !ok {
		return results.File{}, results.ErrFileNotReady
	}
	return file, nil
}

func (f fakeViewer) Order(_ context.Context, orderID, entitlementID string) (results.OrderView, error) {
	if orderID != f.view.Order.ID || entitlementID != entAvailable {
		return results.OrderView{}, orders.ErrNotFound
	}
	return f.view, nil
}

func realChart(t *testing.T) json.RawMessage {
	t.Helper()
	eph, err := ephemeris.New()
	if err != nil {
		t.Fatal(err)
	}
	c, err := natal.Build(context.Background(), eph, natal.Input{Mode: natal.Known,
		Moment: time.Date(1990, 3, 12, 11, 30, 0, 0, time.UTC), Latitude: moscow.Latitude, Longitude: moscow.Longitude})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type stand struct {
	h      http.Handler
	access *fakeAccess
	orders *fakeOrders
}

func newStand(t *testing.T) stand {
	t.Helper()
	return newStandWith(t, nil, nil)
}

func newStandWith(t *testing.T, reading *results.Reading, files map[string]results.File) stand {
	t.Helper()
	acc, ord := newFakeAccess(), &fakeOrders{}
	view := results.OrderView{
		Order: orders.Order{ID: "0193a1b2-0000-7000-8000-0000000d0002", CreatedAt: time.Now(), Name: "Анна", BirthDate: "1990-03-12",
			TimeKind: intake.KindKnown, TimeValue: "14:30", Place: orders.PlaceSnapshot{Name: "Москва", Country: "Россия"}, Chart: realChart(t)},
		Generation: generation.Status{Status: generation.StatusQueued},
		TXT:        results.FilePending, PNG: results.FilePending, PDF: results.FilePending,
	}
	return stand{
		access: acc, orders: ord,
		h: NewHandler(Options{
			Logger: discardLogger(), Public: PublicConfig{Environment: "test"},
			Sessions: &fakeSessions{}, Access: acc, CodeLogin: true, Orders: ord, Results: fakeViewer{view: view, reading: reading, files: files},
			Cookie: CookieConfig{Secure: true}, AllowedOrigins: []string{"https://cosmos.test"},
		}),
	}
}

type call struct {
	method, path, body string
	cookie             string
	header             map[string]string
}

func (s stand) do(t *testing.T, c call) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	if c.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-lk_sid", Value: c.cookie})
	}
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	return req, rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__Host-lk_sid" {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
				t.Errorf("cookie attributes: %+v", c)
			}
			return c.Value
		}
	}
	return ""
}

func login(code string, replace bool) string {
	if replace {
		return `{"code":"` + code + `","replace_session":true}`
	}
	return `{"code":"` + code + `"}`
}

func TestCodeLoginAndSession(t *testing.T) {
	s := newStand(t)
	router := contractRouter(t)

	req, rec := s.do(t, call{method: "GET", path: "/api/v1/session"})
	checkContract(t, router, req, rec)
	if !strings.Contains(rec.Body.String(), `"anonymous"`) {
		t.Fatalf("no cookie: %s", rec.Body.String())
	}

	for _, c := range []struct {
		body   string
		status int
		code   string
	}{
		{`{}`, 400, codeValidationFailed},
		{`{"code":"x","extra":1}`, 400, codeValidationFailed},
		{login(codeBad, false), 422, codeCodeMalformed},
		{login(codeBlocked, false), 422, codeCodeInvalid},
		{login(codeBound, false), 403, codeCodeBoundToAccount},
	} {
		req, rec := s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: c.body})
		checkContract(t, router, req, rec)
		if rec.Code != c.status || decodeProblem(t, rec).Code != c.code {
			t.Errorf("%s: %d %s", c.body, rec.Code, rec.Body.String())
		}
		if sessionCookie(t, rec) != "" {
			t.Errorf("%s: an error must not issue a session", c.body)
		}
	}

	req, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false)})
	checkContract(t, router, req, rec)
	tk := sessionCookie(t, rec)
	if rec.Code != 200 || tk == "" || !strings.Contains(rec.Body.String(), `"code_mask":"A001"`) {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}

	// The same code again: 200, no new session.
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false), cookie: tk})
	if rec.Code != 200 || sessionCookie(t, rec) != "" {
		t.Errorf("repeat: %d, cookie %q", rec.Code, sessionCookie(t, rec))
	}
	// Another code without consent: 409, the session stays.
	req, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeOther, false), cookie: tk})
	checkContract(t, router, req, rec)
	if rec.Code != 409 || decodeProblem(t, rec).Code != codeSessionConflict {
		t.Errorf("conflict: %d %s", rec.Code, rec.Body.String())
	}
	req, rec = s.do(t, call{method: "GET", path: "/api/v1/session", cookie: tk})
	checkContract(t, router, req, rec)
	if !strings.Contains(rec.Body.String(), entAvailable) {
		t.Errorf("session after conflict: %s", rec.Body.String())
	}
	// Replace: a new session; the old token is dead.
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeOther, true), cookie: tk})
	tk2 := sessionCookie(t, rec)
	if rec.Code != 200 || tk2 == "" || tk2 == tk {
		t.Errorf("replace: %d", rec.Code)
	}
	_, rec = s.do(t, call{method: "GET", path: "/api/v1/session", cookie: tk})
	if !strings.Contains(rec.Body.String(), `"anonymous"`) {
		t.Errorf("old session still alive: %s", rec.Body.String())
	}

	// A consumed code: session with order_id.
	req, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeConsumed, true), cookie: tk2})
	checkContract(t, router, req, rec)
	if !strings.Contains(rec.Body.String(), `"order_id":"`+orderSpent+`"`) {
		t.Errorf("consumed: %s", rec.Body.String())
	}

	// Blocked after login: the client sees anonymous.
	tk3 := sessionCookie(t, rec)
	ent, _ := s.access.Get(context.Background(), entConsumed)
	ent.CodeBlocked = true
	s.access.set(ent)
	_, rec = s.do(t, call{method: "GET", path: "/api/v1/session", cookie: tk3})
	if !strings.Contains(rec.Body.String(), `"anonymous"`) {
		t.Errorf("blocked session: %s", rec.Body.String())
	}
}

const orderBody = `{"entitlement_id":"` + entAvailable + `","consent_version":"v1","profile":{"name":"Анна","birth_date":"1990-03-12","place_id":"524901","time":{"kind":"known","value":"14:30","source":"document","accuracy_minutes":0}}}`

func TestCreateOrderEndpoint(t *testing.T) {
	s := newStand(t)
	router := contractRouter(t)
	key := map[string]string{"Idempotency-Key": "key-0000000000000001"}

	req, rec := s.do(t, call{method: "POST", path: "/api/v1/orders", body: orderBody, header: key})
	checkContract(t, router, req, rec)
	if rec.Code != 401 {
		t.Fatalf("no session: %d", rec.Code)
	}
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false)})
	tk := sessionCookie(t, rec)

	req, rec = s.do(t, call{method: "POST", path: "/api/v1/orders", body: orderBody, cookie: tk})
	checkContract(t, router, req, rec)
	if rec.Code != 400 {
		t.Errorf("no key: %d", rec.Code)
	}
	foreign := strings.Replace(orderBody, entAvailable, entOther, 1)
	req, rec = s.do(t, call{method: "POST", path: "/api/v1/orders", body: foreign, cookie: tk, header: key})
	checkContract(t, router, req, rec)
	if rec.Code != 404 {
		t.Errorf("foreign entitlement: %d", rec.Code)
	}

	s.orders.created = orders.Created{ID: "0193a1b2-0000-7000-8000-0000000d0002", New: true}
	req, rec = s.do(t, call{method: "POST", path: "/api/v1/orders", body: orderBody, cookie: tk, header: key})
	checkContract(t, router, req, rec)
	if rec.Code != 201 || s.orders.got.IdempotencyKey != key["Idempotency-Key"] || s.orders.got.Profile.Name != "Анна" {
		t.Errorf("create: %d %+v", rec.Code, s.orders.got)
	}
	s.orders.created.New = false
	req, rec = s.do(t, call{method: "POST", path: "/api/v1/orders", body: orderBody, cookie: tk, header: key})
	checkContract(t, router, req, rec)
	if rec.Code != 200 {
		t.Errorf("repeat: %d", rec.Code)
	}

	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{orders.ErrCreationUnavailable, 403, codeCreationUnavailable},
		{&orders.UsedError{OrderID: orderSpent}, 409, codeEntitlementUsed},
		{orders.ErrEntitlementBlocked, 409, codeEntitlementBlocked},
		{orders.ErrConsentOutdated, 409, codeConsentOutdated},
		{orders.ErrIdempotencyReused, 409, codeIdempotencyKeyReused},
		{orders.ErrCalculationFailed, 422, codeCalculationFailed},
		{&intake.ValidationError{Code: intake.CodeAmbiguousTime, Detail: "x", Fields: map[string]string{"time.value": "x"}}, 422, intake.CodeAmbiguousTime},
		{errors.New("db down"), 500, codeInternalError},
	} {
		s.orders.err = c.err
		req, rec := s.do(t, call{method: "POST", path: "/api/v1/orders", body: orderBody, cookie: tk, header: key})
		checkContract(t, router, req, rec)
		if rec.Code != c.status || decodeProblem(t, rec).Code != c.code {
			t.Errorf("%v: %d %s", c.err, rec.Code, rec.Body.String())
		}
	}
}

func TestGetOrderEndpoint(t *testing.T) {
	s := newStand(t)
	router := contractRouter(t)
	path := "/api/v1/orders/0193a1b2-0000-7000-8000-0000000d0002"

	req, rec := s.do(t, call{method: "GET", path: path})
	checkContract(t, router, req, rec)
	if rec.Code != 401 {
		t.Fatalf("no session: %d", rec.Code)
	}
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false)})
	tk := sessionCookie(t, rec)

	req, rec = s.do(t, call{method: "GET", path: path, cookie: tk})
	checkContract(t, router, req, rec)
	etag := rec.Header().Get("ETag")
	if rec.Code != 200 || !strings.HasPrefix(etag, `W/"`) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("get: %d etag=%q %s", rec.Code, etag, rec.Body.String())
	}
	req, rec = s.do(t, call{method: "GET", path: path, cookie: tk, header: map[string]string{"If-None-Match": etag}})
	checkContract(t, router, req, rec)
	if rec.Code != 304 || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag {
		t.Errorf("conditional: %d", rec.Code)
	}
	for _, p := range []string{"/api/v1/orders/not-a-uuid", "/api/v1/orders/" + orderSpent} {
		req, rec = s.do(t, call{method: "GET", path: p, cookie: tk})
		checkContract(t, router, req, rec)
		if rec.Code != 404 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestOriginGuard(t *testing.T) {
	s := newStand(t)
	_, rec := s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false),
		header: map[string]string{"Origin": "https://evil.test"}})
	if rec.Code != 403 || sessionCookie(t, rec) != "" {
		t.Errorf("foreign origin: %d", rec.Code)
	}
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false),
		header: map[string]string{"Origin": "https://cosmos.test"}})
	if rec.Code != 200 {
		t.Errorf("own origin: %d", rec.Code)
	}
	_, rec = s.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false),
		header: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
	if rec.Code != 400 {
		t.Errorf("form post: %d", rec.Code)
	}
}

func TestReadingAndFileEndpoints(t *testing.T) {
	router := contractRouter(t)
	const id = "0193a1b2-0000-7000-8000-0000000d0002"
	reading := &results.Reading{SchemaVersion: "reading/1", WordCount: 42, Summary: "Резюме.",
		Questions: []string{"Один?", "Два?", "Три?", "Четыре?", "Пять?"}}
	for _, key := range generation.SectionKeys {
		reading.Sections = append(reading.Sections, generation.ClientSection{Key: key, Title: "Глава", Text: "Первый абзац.\n\nВторой абзац."})
	}
	png := []byte("\x89PNG\r\n\x1a\n")
	ready := newStandWith(t, reading, map[string]results.File{
		"txt": {Name: "razbor.txt", ContentType: "text/plain; charset=utf-8", Body: []byte("Резюме.\n")},
		"png": {Name: "illyustraciya.png", ContentType: "image/png", Body: png},
		"pdf": {Name: "razbor.pdf", ContentType: "application/pdf", Body: []byte("%PDF-1.7\n")},
	})
	waiting := newStand(t)

	for _, s := range []stand{ready, waiting} {
		req, rec := s.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/reading"})
		checkContract(t, router, req, rec)
		if rec.Code != 401 {
			t.Fatalf("no session: %d", rec.Code)
		}
	}
	_, rec := waiting.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false)})
	tkWaiting := sessionCookie(t, rec)
	_, rec = ready.do(t, call{method: "POST", path: "/api/v1/auth/code", body: login(codeAvailable, false)})
	tk := sessionCookie(t, rec)

	req, rec := waiting.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/reading", cookie: tkWaiting})
	checkContract(t, router, req, rec)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "reading_not_ready") {
		t.Fatalf("not ready: %d %s", rec.Code, rec.Body.String())
	}
	req, rec = waiting.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/files/png", cookie: tkWaiting})
	checkContract(t, router, req, rec)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "files_not_ready") {
		t.Fatalf("png not ready: %d %s", rec.Code, rec.Body.String())
	}

	req, rec = ready.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/reading", cookie: tk})
	checkContract(t, router, req, rec)
	etag := rec.Header().Get("ETag")
	if rec.Code != 200 || !strings.HasPrefix(etag, `W/"`) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("reading: %d %q %s", rec.Code, etag, rec.Body.String())
	}
	req, rec = ready.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/reading", cookie: tk,
		header: map[string]string{"If-None-Match": etag}})
	checkContract(t, router, req, rec)
	if rec.Code != 304 {
		t.Errorf("conditional reading: %d", rec.Code)
	}

	for kind, wantType := range map[string]string{"txt": "text/plain; charset=utf-8", "png": "image/png", "pdf": "application/pdf"} {
		req, rec = ready.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/files/" + kind, cookie: tk})
		checkContract(t, router, req, rec)
		h := rec.Header()
		if rec.Code != 200 || h.Get("Content-Type") != wantType || h.Get("Cache-Control") != "private, no-store" ||
			!strings.HasPrefix(h.Get("Content-Disposition"), "attachment; filename*=UTF-8''") {
			t.Errorf("%s: %d %v", kind, rec.Code, h)
		}
	}
	req, rec = waiting.do(t, call{method: "GET", path: "/api/v1/orders/" + id + "/files/pdf", cookie: tkWaiting})
	checkContract(t, router, req, rec)
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "files_not_ready") {
		t.Errorf("pdf not ready: %d", rec.Code)
	}
	for _, p := range []string{"/api/v1/orders/" + id + "/files/doc", "/api/v1/orders/" + orderSpent + "/reading", "/api/v1/orders/" + orderSpent + "/files/txt"} {
		_, rec = ready.do(t, call{method: "GET", path: p, cookie: tk})
		if rec.Code != 404 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}
