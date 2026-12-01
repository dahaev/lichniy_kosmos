package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
)

// ProfileChecker validates a birth profile; intake.Checker satisfies it.
type ProfileChecker interface {
	Check(ctx context.Context, p intake.Profile) (intake.Checked, error)
}

// Request DTOs use pointers so a missing or null field is a structural
// error (400), told apart from a wrong value (422).
type profileRequest struct {
	Name      *string         `json:"name"`
	BirthDate *string         `json:"birth_date"`
	PlaceID   *string         `json:"place_id"`
	Time      json.RawMessage `json:"time"`
}

type birthTimeRequest struct {
	Kind            *string `json:"kind"`
	Value           *string `json:"value"`
	Source          *string `json:"source"`
	AccuracyMinutes *int    `json:"accuracy_minutes"`
}

type birthTimeDTO struct {
	Kind            string  `json:"kind"`
	Value           *string `json:"value,omitempty"`
	Source          *string `json:"source,omitempty"`
	AccuracyMinutes *int    `json:"accuracy_minutes,omitempty"`
}

type profileDTO struct {
	Name      string       `json:"name"`
	BirthDate string       `json:"birth_date"`
	PlaceID   string       `json:"place_id"`
	Time      birthTimeDTO `json:"time"`
}

type profileCheckDTO struct {
	Profile profileDTO `json:"profile"`
	Place   placeDTO   `json:"place"`
}

var errMalformed = errors.New("malformed profile")

// decodeStrict reads exactly one JSON value without unknown fields.
func decodeStrict(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errMalformed
	}
	return nil
}

// decodeProfile maps the request body to intake.Profile. Any shape problem —
// not JSON, unknown or missing fields, wrong types, unknown time kind — is
// errMalformed; value rules are intake's business.
func decodeProfile(body io.Reader) (intake.Profile, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return intake.Profile{}, errMalformed
	}
	var req profileRequest
	if err := decodeStrict(data, &req); err != nil || req.Name == nil || req.BirthDate == nil || req.PlaceID == nil || len(req.Time) == 0 {
		return intake.Profile{}, errMalformed
	}
	var t birthTimeRequest
	if err := decodeStrict(req.Time, &t); err != nil || t.Kind == nil {
		return intake.Profile{}, errMalformed
	}
	p := intake.Profile{Name: *req.Name, BirthDate: *req.BirthDate, PlaceID: *req.PlaceID}
	switch *t.Kind {
	case intake.KindUnknown:
		if t.Value != nil || t.Source != nil || t.AccuracyMinutes != nil {
			return intake.Profile{}, errMalformed
		}
		p.Time = intake.BirthTime{Kind: intake.KindUnknown}
	case intake.KindKnown:
		if t.Value == nil || t.Source == nil || t.AccuracyMinutes == nil {
			return intake.Profile{}, errMalformed
		}
		p.Time = intake.BirthTime{Kind: intake.KindKnown, Value: *t.Value, Source: *t.Source, AccuracyMinutes: *t.AccuracyMinutes}
	default:
		return intake.Profile{}, errMalformed
	}
	return p, nil
}

func toProfileDTO(p intake.Profile) profileDTO {
	t := birthTimeDTO{Kind: p.Time.Kind}
	if p.Time.Kind == intake.KindKnown {
		value, source, accuracy := p.Time.Value, p.Time.Source, p.Time.AccuracyMinutes
		t.Value, t.Source, t.AccuracyMinutes = &value, &source, &accuracy
	}
	return profileDTO{Name: p.Name, BirthDate: p.BirthDate, PlaceID: p.PlaceID, Time: t}
}

func handleProfileCheck(checker ProfileChecker, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		profile, err := decodeProfile(r.Body)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, "Не удалось прочитать анкету.")
			return
		}
		checked, err := checker.Check(r.Context(), profile)
		var verr *intake.ValidationError
		if errors.As(err, &verr) {
			writeProblemFields(w, r, http.StatusUnprocessableEntity, verr.Code, verr.Detail, verr.Fields)
			return
		}
		if err != nil {
			internalError(w, r, log, "profile check failed", err)
			return
		}
		writeJSON(w, http.StatusOK, profileCheckDTO{Profile: toProfileDTO(checked.Profile), Place: toPlaceDTO(checked.Place)})
	}
}
