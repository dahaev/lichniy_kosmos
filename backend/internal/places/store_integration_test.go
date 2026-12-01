package places

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/postgres"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/secret"
	"github.com/dahaev/lichniy_kosmos/backend/migrations"
)

// newTestStore needs a disposable database (`make test-integration`); it
// loads the sample dump.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("COSMOS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("COSMOS_TEST_DATABASE_URL not set; run `make test-integration`")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.Open(ctx, secret.New(url), 4)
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

	entries, _ := parseSample(t)
	store := NewStore(pool)
	if err := store.Replace(ctx, entries); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	return store
}

func names(found []Place) []string {
	out := make([]string, len(found))
	for i, p := range found {
		out[i] = p.Name
	}
	return out
}

func TestStoreSearch(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	tests := []struct {
		q    string
		want []string
	}{
		{q: "моск", want: []string{"Москва", "Москва"}},      // the capital outranks the village
		{q: "  МОСКВА ", want: []string{"Москва", "Москва"}}, // case and spaces fold
		{q: "петербург", want: []string{"Санкт-Петербург"}},  // word inside the name
		{q: "санкт-пет", want: []string{"Санкт-Петербург"}},  // hyphen as typed
		{q: "ленинград", want: []string{"Санкт-Петербург"}},  // historic name finds the current place
		{q: "свердл", want: []string{"Екатеринбург"}},
		{q: "кенигсберг", want: []string{"Калининград"}},     // ё folds
		{q: "petersburg", want: []string{"Санкт-Петербург"}}, // GeoNames name
		{q: "мюнхен", want: nil},                             // no Russian name in the sample
		{q: "munich", want: []string{"Munich"}},
		{q: "%", want: nil}, // LIKE wildcards are literal
		{q: "_а", want: nil},
		{q: "к", want: nil},     // too short
		{q: "арбат", want: nil}, // PPLX skipped
	}
	for _, tt := range tests {
		got, err := store.Search(ctx, tt.q)
		if err != nil {
			t.Fatalf("Search(%q): %v", tt.q, err)
		}
		if !slices.Equal(names(got), tt.want) {
			t.Errorf("Search(%q) = %q, want %q", tt.q, names(got), tt.want)
		}
	}

	capital, err := store.Search(ctx, "моск")
	if err != nil || capital[0].ID != "524901" || capital[1].Region != "Тверская область" {
		t.Errorf("Search(моск) = %+v, %v", capital, err)
	}
}

func TestStoreSearchLimitAndExactFirst(t *testing.T) {
	store := newTestStore(t)
	got, err := store.Search(context.Background(), "ка")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || len(got) > SearchLimit {
		t.Fatalf("Search(ка) returned %d places", len(got))
	}
	// «Казань» (1.2 M) precedes «Казачинское» (4.6 k) and «Калининград».
	if got[0].Name != "Казань" {
		t.Errorf("Search(ка)[0] = %s, want Казань", got[0].Name)
	}
}

func TestStoreGet(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	p, err := store.Get(ctx, "551487")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	want := Place{ID: "551487", Name: "Казань", Region: "Республика Татарстан", Country: "Россия",
		Latitude: 55.78874, Longitude: 49.12214, TimeZone: "Europe/Moscow"}
	if p != want {
		t.Errorf("Get = %+v\nwant %+v", p, want)
	}
	for _, id := range []string{"1", "ru-msk", "", "1500002"} {
		if _, err := store.Get(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) error = %v, want ErrNotFound", id, err)
		}
	}
}

func TestStoreReplaceIsRepeatable(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	entries, _ := parseSample(t)
	if err := store.Replace(ctx, entries[:3]); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	if n, err := store.Count(ctx); err != nil || n != 3 {
		t.Errorf("Count = %d, %v; want 3", n, err)
	}
	if err := store.Replace(ctx, entries); err != nil {
		t.Fatalf("second Replace: %v", err)
	}
	if n, _ := store.Count(ctx); n != int64(len(entries)) {
		t.Errorf("Count = %d, want %d", n, len(entries))
	}
}
