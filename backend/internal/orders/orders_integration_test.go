package orders_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/access"
	"github.com/dahaev/lichniy_kosmos/backend/internal/astro/ephemeris"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/secret"
	"github.com/dahaev/lichniy_kosmos/backend/migrations"
)

// Synthetic place: the test does not depend on the shared places table.
type fakePlaces struct{}

func (fakePlaces) Get(_ context.Context, id string) (places.Place, error) {
	if id != "524901" {
		return places.Place{}, places.ErrNotFound
	}
	return places.Place{ID: "524901", Name: "Москва", Country: "Россия", Latitude: 55.75222, Longitude: 37.61556, TimeZone: "Europe/Moscow"}, nil
}

const consent = "test-consent-1"

type env struct {
	pool   *pgxpool.Pool
	access *access.Service
	orders *orders.Service
}

func newEnv(t *testing.T, cfg orders.Config) env {
	t.Helper()
	url := os.Getenv("COSMOS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("COSMOS_TEST_DATABASE_URL not set; run `make test-integration`")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.Open(ctx, secret.New(url), 60)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(pool.Close)
	m, err := postgres.NewMigrator(pool, migrations.FS)
	if err != nil {
		t.Fatalf("NewMigrator: %v", err)
	}
	defer func() { _ = m.Close() }()
	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	acc := access.NewService(pool, access.Keys{LookupKey: key, VaultKey: key}, time.Now)
	checker, err := intake.NewChecker(fakePlaces{}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	eph, err := ephemeris.New()
	if err != nil {
		t.Fatal(err)
	}
	return env{pool: pool, access: acc, orders: orders.NewService(pool, checker, eph, cfg, time.Now)}
}

func openCfg() orders.Config { return orders.Config{Open: true, ConsentVersion: consent} }

// newCodes creates, optionally issues and exports n synthetic codes.
func (e env) newCodes(t *testing.T, n int, issue bool) []string {
	t.Helper()
	ctx := context.Background()
	batch, created, err := e.access.CreateBatch(ctx, "test", n, fmt.Sprintf("test-%s-%d", t.Name(), time.Now().UnixNano()))
	if err != nil || !created {
		t.Fatalf("CreateBatch: %v, created=%v", err, created)
	}
	if issue {
		if err := e.access.IssueBatch(ctx, batch.ID); err != nil {
			t.Fatalf("IssueBatch: %v", err)
		}
	}
	codes, err := e.access.ExportBatch(ctx, batch.ID)
	if err != nil || len(codes) != n {
		t.Fatalf("ExportBatch: %v (%d)", err, len(codes))
	}
	out := make([]string, n)
	for i, c := range codes {
		out[i] = c.Code
	}
	return out
}

func (e env) login(t *testing.T, code string) access.Entitlement {
	t.Helper()
	ent, err := e.access.Login(context.Background(), code)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return ent
}

func knownProfile(name string) intake.Profile {
	return intake.Profile{Name: name, BirthDate: "1990-03-12", PlaceID: "524901",
		Time: intake.BirthTime{Kind: intake.KindKnown, Value: "14:30", Source: intake.SourceDocument}}
}

func request(ent access.Entitlement, key string, p intake.Profile) orders.CreateRequest {
	return orders.CreateRequest{EntitlementID: ent.ID, IdempotencyKey: key, ConsentVersion: consent, Profile: p}
}

func TestCodeLogin(t *testing.T) {
	e := newEnv(t, openCfg())
	ctx := context.Background()

	prepared := e.newCodes(t, 1, false)[0]
	if _, err := e.access.Login(ctx, prepared); !errors.Is(err, access.ErrInvalid) {
		t.Fatalf("prepared code: want ErrInvalid, got %v", err)
	}
	if _, err := e.access.Login(ctx, "LK-00000-00000-00000-00000-00000"); !errors.Is(err, access.ErrInvalid) && !errors.Is(err, access.ErrMalformed) {
		t.Fatalf("unknown code: got %v", err)
	}
	if _, err := e.access.Login(ctx, "ABCD-1234"); !errors.Is(err, access.ErrMalformed) {
		t.Fatalf("malformed: want ErrMalformed, got %v", err)
	}

	code := e.newCodes(t, 1, true)[0]
	first := e.login(t, code)
	if first.State != access.StateAvailable || first.Mask == "" {
		t.Fatalf("first login: %+v", first)
	}
	again := e.login(t, code) // repeated activation: same entitlement, nothing spent
	if again.ID != first.ID || again.State != access.StateAvailable {
		t.Fatalf("repeat login: %+v, want %+v", again, first)
	}

	if err := e.access.Block(ctx, code, "test"); err != nil {
		t.Fatalf("Block: %v", err)
	}
	if _, err := e.access.Login(ctx, code); !errors.Is(err, access.ErrInvalid) {
		t.Fatalf("blocked code: want ErrInvalid, got %v", err)
	}
}

func TestCreateOrderPerChartMode(t *testing.T) {
	e := newEnv(t, openCfg())
	ctx := context.Background()
	profiles := map[string]intake.Profile{
		"known":   knownProfile("Анна"),
		"range":   {Name: "Анна", BirthDate: "1990-03-12", PlaceID: "524901", Time: intake.BirthTime{Kind: intake.KindKnown, Value: "14:30", Source: intake.SourceApproximate, AccuracyMinutes: 60}},
		"unknown": {Name: "Анна", BirthDate: "1990-03-12", PlaceID: "524901", Time: intake.BirthTime{Kind: intake.KindUnknown}},
	}
	codes := e.newCodes(t, len(profiles), true)
	i := 0
	for mode, p := range profiles {
		ent := e.login(t, codes[i])
		i++
		created, err := e.orders.Create(ctx, request(ent, "key-"+mode+"-0000000000000", p))
		if err != nil || !created.New {
			t.Fatalf("%s: Create = %+v, %v", mode, created, err)
		}

		var chartJSON []byte
		var version string
		if err := e.pool.QueryRow(ctx, `SELECT chart, chart_version FROM orders.orders WHERE id = $1 AND entitlement_id = $2`,
			created.ID, ent.ID).Scan(&chartJSON, &version); err != nil {
			t.Fatalf("%s: order row: %v", mode, err)
		}
		var chart struct {
			Mode   string            `json:"mode"`
			Bodies []json.RawMessage `json:"bodies"`
			Houses []json.RawMessage `json:"houses"`
		}
		if err := json.Unmarshal(chartJSON, &chart); err != nil {
			t.Fatal(err)
		}
		if version != "natal/2" || chart.Mode != mode || len(chart.Bodies) != 10 || (mode == "known") != (len(chart.Houses) == 12) {
			t.Errorf("%s: chart version=%s mode=%s bodies=%d houses=%d", mode, version, chart.Mode, len(chart.Bodies), len(chart.Houses))
		}

		after, err := e.access.Get(ctx, ent.ID)
		if err != nil || after.State != access.StateConsumed || after.OrderID != created.ID {
			t.Errorf("%s: entitlement after order: %+v, %v", mode, after, err)
		}
		st, err := generation.StatusOf(ctx, e.pool, created.ID)
		if err != nil || st.Status != generation.StatusQueued || st.ReadingReady {
			t.Errorf("%s: status = %+v, %v", mode, st, err)
		}
		var facts string
		if err := e.pool.QueryRow(ctx, `SELECT input::text FROM generation.jobs WHERE order_id = $1`, created.ID).Scan(&facts); err != nil {
			t.Fatal(err)
		}
		if containsAny(facts, "time_basis", "1990", "Анна", "524901") {
			t.Errorf("%s: generation input leaks personal data: %s", mode, facts)
		}

		got, err := e.orders.Get(ctx, created.ID, ent.ID)
		if err != nil || got.Name != "Анна" || got.Place.Name != "Москва" {
			t.Errorf("%s: Get = %+v, %v", mode, got, err)
		}
		if _, err := e.orders.Get(ctx, created.ID, "00000000-0000-7000-8000-000000000000"); !errors.Is(err, orders.ErrNotFound) {
			t.Errorf("%s: foreign read: want ErrNotFound, got %v", mode, err)
		}
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestCreateOrderRepeatsAndConflicts(t *testing.T) {
	e := newEnv(t, openCfg())
	ctx := context.Background()
	ent := e.login(t, e.newCodes(t, 1, true)[0])

	first, err := e.orders.Create(ctx, request(ent, "key-a-000000000000000", knownProfile("Анна")))
	if err != nil || !first.New {
		t.Fatalf("first: %+v, %v", first, err)
	}
	cases := []struct {
		name string
		key  string
		p    intake.Profile
		want error
	}{
		{"same key, same request", "key-a-000000000000000", knownProfile("Анна"), nil},
		{"other key, same request", "key-b-000000000000000", knownProfile("  Анна "), nil},
		{"same key, other request", "key-a-000000000000000", knownProfile("Борис"), orders.ErrIdempotencyReused},
	}
	for _, c := range cases {
		got, err := e.orders.Create(ctx, request(ent, c.key, c.p))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
		if c.want == nil && (got.ID != first.ID || got.New) {
			t.Errorf("%s: got %+v, want the same order %s", c.name, got, first.ID)
		}
	}
	var used *orders.UsedError
	if _, err := e.orders.Create(ctx, request(ent, "key-c-000000000000000", knownProfile("Борис"))); !errors.As(err, &used) || used.OrderID != first.ID {
		t.Errorf("other key, other request: want UsedError(%s), got %v", first.ID, err)
	}
	// A later login with the spent code returns the order (open the previous result).
	again, err := e.access.Get(ctx, ent.ID)
	if err != nil || again.OrderID != first.ID {
		t.Errorf("entitlement: %+v, %v", again, err)
	}
}

func TestCreateOrderRefusalsKeepEntitlement(t *testing.T) {
	ctx := context.Background()
	closed := newEnv(t, orders.Config{Open: false, ConsentVersion: consent})
	ent := closed.login(t, closed.newCodes(t, 1, true)[0])
	if _, err := closed.orders.Create(ctx, request(ent, "key-closed-0000000000", knownProfile("Анна"))); !errors.Is(err, orders.ErrCreationUnavailable) {
		t.Errorf("closed: want ErrCreationUnavailable, got %v", err)
	}

	e := newEnv(t, openCfg())
	codes := e.newCodes(t, 3, true)

	ent = e.login(t, codes[0])
	req := request(ent, "key-consent-000000000", knownProfile("Анна"))
	req.ConsentVersion = "old"
	if _, err := e.orders.Create(ctx, req); !errors.Is(err, orders.ErrConsentOutdated) {
		t.Errorf("consent: want ErrConsentOutdated, got %v", err)
	}
	bad := knownProfile("")
	var verr *intake.ValidationError
	if _, err := e.orders.Create(ctx, request(ent, "key-invalid-000000000", bad)); !errors.As(err, &verr) {
		t.Errorf("invalid profile: want ValidationError, got %v", err)
	}
	nonexistent := knownProfile("Анна")
	nonexistent.BirthDate, nonexistent.Time.Value = "1990-03-25", "02:30" // Moscow spring-forward gap
	if _, err := e.orders.Create(ctx, request(ent, "key-gap-0000000000000", nonexistent)); !errors.As(err, &verr) || verr.Code != intake.CodeNonexistentTime {
		t.Errorf("nonexistent time: want %s, got %v", intake.CodeNonexistentTime, err)
	}
	if after, _ := e.access.Get(ctx, ent.ID); after.State != access.StateAvailable {
		t.Errorf("after refusals the entitlement is %s, want available", after.State)
	}

	blocked := e.login(t, codes[1])
	if err := e.access.Block(ctx, codes[1], "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.Create(ctx, request(blocked, "key-blocked-000000000", knownProfile("Анна"))); !errors.Is(err, orders.ErrEntitlementBlocked) {
		t.Errorf("blocked: want ErrEntitlementBlocked, got %v", err)
	}
}

// TestCreateOrderConcurrent: 50 goroutines race for one entitlement with
// different keys and two different profiles → exactly one order.
func TestCreateOrderConcurrent(t *testing.T) {
	e := newEnv(t, openCfg())
	ctx := context.Background()
	ent := e.login(t, e.newCodes(t, 1, true)[0])

	const n = 50
	ids := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			name := "Анна"
			if i%2 == 1 {
				name = "Борис"
			}
			c, err := e.orders.Create(ctx, request(ent, fmt.Sprintf("key-race-%04d-00000000", i), knownProfile(name)))
			ids[i], errs[i] = c.ID, err
		})
	}
	close(start)
	wg.Wait()

	var count int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM orders.orders WHERE entitlement_id = $1`, ent.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("orders for one entitlement: %d, want 1", count)
	}
	var orderID string
	if err := e.pool.QueryRow(ctx, `SELECT id FROM orders.orders WHERE entitlement_id = $1`, ent.ID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	ok, used := 0, 0
	for i := range n {
		var u *orders.UsedError
		switch {
		case errs[i] == nil && ids[i] == orderID:
			ok++
		case errors.As(errs[i], &u) && u.OrderID == orderID:
			used++
		default:
			t.Errorf("goroutine %d: id=%s err=%v", i, ids[i], errs[i])
		}
	}
	if ok == 0 || ok+used != n {
		t.Errorf("same order: %d, entitlement_used: %d", ok, used)
	}
	var steps int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM generation.steps WHERE order_id = $1`, orderID).Scan(&steps); err != nil || steps != 2 {
		t.Errorf("generation steps: %d, %v", steps, err)
	}
}
