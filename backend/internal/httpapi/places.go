package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/dahaev/lichniy_kosmos/backend/internal/places"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/observability"
)

const (
	codeValidationFailed = "validation_failed"
	codePlaceNotFound    = "place_not_found"
)

// PlaceDirectory is the place search; places.Store satisfies it.
type PlaceDirectory interface {
	Search(ctx context.Context, q string) ([]places.Place, error)
	Get(ctx context.Context, id string) (places.Place, error)
}

type placeDTO struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Region    string  `json:"region,omitempty"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Timezone  string  `json:"timezone"`
}

func toPlaceDTO(p places.Place) placeDTO {
	return placeDTO{ID: p.ID, Name: p.Name, Region: p.Region, Country: p.Country,
		Latitude: p.Latitude, Longitude: p.Longitude, Timezone: p.TimeZone}
}

type placeListDTO struct {
	Items []placeDTO `json:"items"`
}

const (
	placeQueryMin = 2
	placeQueryMax = 100
)

func handleSearchPlaces(dir PlaceDirectory, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if n := utf8.RuneCountInString(q); n < placeQueryMin || n > placeQueryMax {
			writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, "Введи от 2 до 100 символов названия.")
			return
		}
		found, err := dir.Search(r.Context(), q)
		if err != nil {
			internalError(w, r, log, "place search failed", err)
			return
		}
		items := make([]placeDTO, 0, len(found))
		for _, p := range found {
			items = append(items, toPlaceDTO(p))
		}
		writeJSON(w, http.StatusOK, placeListDTO{Items: items})
	}
}

func handleGetPlace(dir PlaceDirectory, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := dir.Get(r.Context(), r.PathValue("id"))
		if errors.Is(err, places.ErrNotFound) {
			writeProblem(w, r, http.StatusNotFound, codePlaceNotFound, "Этого места нет в справочнике.")
			return
		}
		if err != nil {
			internalError(w, r, log, "place lookup failed", err)
			return
		}
		writeJSON(w, http.StatusOK, toPlaceDTO(p))
	}
}

// internalError logs the cause (never user input) and answers a generic 500.
func internalError(w http.ResponseWriter, r *http.Request, log *slog.Logger, msg string, err error) {
	log.ErrorContext(r.Context(), msg,
		slog.String("request_id", observability.RequestID(r.Context())),
		slog.Any("error", err))
	writeProblem(w, r, http.StatusInternalServerError, codeInternalError, "Внутренняя ошибка сервера.")
}
