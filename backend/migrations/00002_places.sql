-- Place directory (ARCHITECTURE_MVP_v2 §7.2, slice B1). Filled only by
-- `cosmos places import` from a GeoNames dump; the API reads it.

-- +goose Up
CREATE TABLE places.places (
    id           bigint PRIMARY KEY,            -- GeoNames geonameid, stable across re-imports
    name_ru      text NOT NULL CHECK (name_ru <> ''),
    name         text NOT NULL,                 -- GeoNames primary name, for support and logs
    admin1_ru    text,
    country_code text NOT NULL CHECK (char_length(country_code) = 2),
    country_ru   text NOT NULL CHECK (country_ru <> ''),
    lat          double precision NOT NULL CHECK (lat BETWEEN -90 AND 90),
    lon          double precision NOT NULL CHECK (lon BETWEEN -180 AND 180),
    tz           text NOT NULL CHECK (tz <> ''),
    population   bigint NOT NULL DEFAULT 0 CHECK (population >= 0)
);

-- Normalised search terms: every name of the place and every word-start
-- suffix of it («петербург» for «санкт петербург»). The C collation lets the
-- primary key b-tree serve `term LIKE 'prefix%'`.
CREATE TABLE places.place_terms (
    term     text COLLATE "C" NOT NULL,
    place_id bigint NOT NULL REFERENCES places.places (id) ON DELETE CASCADE,
    PRIMARY KEY (term, place_id)
);

CREATE INDEX place_terms_place_id ON places.place_terms (place_id);

-- +goose Down
DROP TABLE places.place_terms;
DROP TABLE places.places;
