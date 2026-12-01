package places

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store reads and replaces the directory in the places schema.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a store over the shared pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const placeColumns = `p.id, p.name_ru, COALESCE(p.admin1_ru, ''), p.country_ru, p.lat, p.lon, p.tz`

// Search finds places whose name, or a word in it, starts with q. Exact
// name matches come first, then larger places. A query that folds to fewer
// than two characters matches nothing.
func (s *Store) Search(ctx context.Context, q string) ([]Place, error) {
	norm := Normalize(q)
	if len([]rune(norm)) < 2 {
		return []Place{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+placeColumns+`
		FROM (
			SELECT place_id, bool_or(term = $1) AS exact
			FROM places.place_terms
			WHERE term LIKE $2
			GROUP BY place_id
		) m
		JOIN places.places p ON p.id = m.place_id
		ORDER BY m.exact DESC, p.population DESC, p.id
		LIMIT $3`,
		norm, escapeLike(norm)+"%", SearchLimit)
	if err != nil {
		return nil, fmt.Errorf("places: search: %w", err)
	}
	found, err := pgx.CollectRows(rows, scanPlace)
	if err != nil {
		return nil, fmt.Errorf("places: search: %w", err)
	}
	return found, nil
}

// Get resolves a public id. Ids that are not GeoNames ids are simply unknown.
func (s *Store) Get(ctx context.Context, id string) (Place, error) {
	n, ok := parseID(id)
	if !ok {
		return Place{}, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT `+placeColumns+` FROM places.places p WHERE p.id = $1`, n)
	if err != nil {
		return Place{}, fmt.Errorf("places: get: %w", err)
	}
	place, err := pgx.CollectExactlyOneRow(rows, scanPlace)
	if errors.Is(err, pgx.ErrNoRows) {
		return Place{}, ErrNotFound
	}
	if err != nil {
		return Place{}, fmt.Errorf("places: get: %w", err)
	}
	return place, nil
}

// Count reports how many places are loaded; zero means the import never ran.
func (s *Store) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM places.places`).Scan(&n); err != nil {
		return 0, fmt.Errorf("places: count: %w", err)
	}
	return n, nil
}

func scanPlace(row pgx.CollectableRow) (Place, error) {
	var (
		p  Place
		id int64
	)
	if err := row.Scan(&id, &p.Name, &p.Region, &p.Country, &p.Latitude, &p.Longitude, &p.TimeZone); err != nil {
		return Place{}, err
	}
	p.ID = strconv.FormatInt(id, 10)
	return p, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Replace swaps the whole directory in one transaction: readers keep the old
// data until the commit.
func (s *Store) Replace(ctx context.Context, entries []Entry) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("places: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `TRUNCATE places.place_terms, places.places`); err != nil {
		return fmt.Errorf("places: truncate: %w", err)
	}

	_, err = tx.CopyFrom(ctx, pgx.Identifier{"places", "places"},
		[]string{"id", "name_ru", "name", "admin1_ru", "country_code", "country_ru", "lat", "lon", "tz", "population"},
		pgx.CopyFromSlice(len(entries), func(i int) ([]any, error) {
			e := entries[i]
			var admin1 any
			if e.Region != "" {
				admin1 = e.Region
			}
			return []any{e.GeonameID, e.Name, e.OriginalName, admin1, e.CountryCode, e.Country,
				e.Latitude, e.Longitude, e.TimeZone, e.Population}, nil
		}))
	if err != nil {
		return fmt.Errorf("places: copy places: %w", err)
	}

	type termRow struct {
		term string
		id   int64
	}
	var termRows []termRow
	for _, e := range entries {
		for _, t := range e.Terms {
			termRows = append(termRows, termRow{t, e.GeonameID})
		}
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"places", "place_terms"}, []string{"term", "place_id"},
		pgx.CopyFromSlice(len(termRows), func(i int) ([]any, error) {
			return []any{termRows[i].term, termRows[i].id}, nil
		}))
	if err != nil {
		return fmt.Errorf("places: copy terms: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("places: commit: %w", err)
	}
	return nil
}
