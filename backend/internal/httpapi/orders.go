package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/dahaev/lichniy_kosmos/backend/internal/intake"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
	"github.com/dahaev/lichniy_kosmos/backend/internal/results"
)

// Error codes of order creation and reads (§15.3).
const (
	codeCreationUnavailable  = "creation_unavailable"
	codeEntitlementUsed      = "entitlement_used"
	codeEntitlementBlocked   = "entitlement_blocked"
	codeConsentOutdated      = "consent_outdated"
	codeIdempotencyKeyReused = "idempotency_key_reused"
	codeCalculationFailed    = "calculation_failed"
)

// OrderCreator creates orders; orders.Service satisfies it.
type OrderCreator interface {
	Create(ctx context.Context, req orders.CreateRequest) (orders.Created, error)
}

// OrderViewer reads the client view of an order; results.Service satisfies it.
type OrderViewer interface {
	Order(ctx context.Context, orderID, entitlementID string) (results.OrderView, error)
}

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,80}$`)

type createOrderRequest struct {
	EntitlementID  *string         `json:"entitlement_id"`
	Profile        json.RawMessage `json:"profile"`
	ConsentVersion *string         `json:"consent_version"`
}

type orderCreatedDTO struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func handleCreateOrder(s *sessions, creator OrderCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		data, err := io.ReadAll(r.Body)
		var req createOrderRequest
		if !idempotencyKeyPattern.MatchString(key) || err != nil || decodeStrict(data, &req) != nil ||
			req.EntitlementID == nil || req.ConsentVersion == nil || *req.ConsentVersion == "" || len(req.Profile) == 0 {
			writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, detailRequestUnreadable)
			return
		}
		profile, err := decodeProfile(bytes.NewReader(req.Profile))
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, codeValidationFailed, "Не удалось прочитать анкету.")
			return
		}

		p, ok, err := s.resolve(r)
		if err != nil {
			internalError(w, r, s.log, "session resolve failed", err)
			return
		}
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, codeUnauthenticated, detailUnauthenticated)
			return
		}
		if *req.EntitlementID != p.entitlement.ID {
			writeProblem(w, r, http.StatusNotFound, codeNotFound, "Доступ не найден.")
			return
		}

		created, err := creator.Create(r.Context(), orders.CreateRequest{
			EntitlementID: p.entitlement.ID, IdempotencyKey: key, ConsentVersion: *req.ConsentVersion, Profile: profile,
		})
		var verr *intake.ValidationError
		var used *orders.UsedError
		switch {
		case err == nil:
		case errors.As(err, &verr):
			writeProblemFields(w, r, http.StatusUnprocessableEntity, verr.Code, verr.Detail, verr.Fields)
			return
		case errors.As(err, &used):
			writeProblem(w, r, http.StatusConflict, codeEntitlementUsed, "По этому доступу уже создан разбор.")
			return
		case errors.Is(err, orders.ErrCreationUnavailable):
			writeProblem(w, r, http.StatusForbidden, codeCreationUnavailable, "Создание разбора пока недоступно.")
			return
		case errors.Is(err, orders.ErrNotFound):
			writeProblem(w, r, http.StatusNotFound, codeNotFound, "Доступ не найден.")
			return
		case errors.Is(err, orders.ErrEntitlementBlocked):
			writeProblem(w, r, http.StatusConflict, codeEntitlementBlocked, "Этот код сейчас недоступен. Напиши в поддержку.")
			return
		case errors.Is(err, orders.ErrConsentOutdated):
			writeProblem(w, r, http.StatusConflict, codeConsentOutdated, "Условия обновились. Отметь согласие ещё раз.")
			return
		case errors.Is(err, orders.ErrIdempotencyReused):
			writeProblem(w, r, http.StatusConflict, codeIdempotencyKeyReused, "Этот запрос уже использован для другой анкеты.")
			return
		case errors.Is(err, orders.ErrCalculationFailed):
			s.log.WarnContext(r.Context(), "chart calculation failed", "error", err)
			writeProblem(w, r, http.StatusUnprocessableEntity, codeCalculationFailed,
				"Не удалось рассчитать карту. Доступ не использован. Попробуй ещё раз.")
			return
		default:
			internalError(w, r, s.log, "order creation failed", err)
			return
		}
		status := http.StatusOK
		if created.New {
			status = http.StatusCreated
		}
		writeJSON(w, status, orderCreatedDTO{ID: created.ID, Status: "queued"})
	}
}

type orderPlaceDTO struct {
	Name    string `json:"name"`
	Region  string `json:"region,omitempty"`
	Country string `json:"country"`
}

type orderTimeDTO struct {
	Kind            string `json:"kind"`
	Value           string `json:"value,omitempty"`
	AccuracyMinutes *int   `json:"accuracy_minutes,omitempty"`
}

type orderProfileDTO struct {
	Name      string        `json:"name"`
	BirthDate string        `json:"birth_date"`
	Place     orderPlaceDTO `json:"place"`
	Time      orderTimeDTO  `json:"time"`
}

type generationDTO struct {
	ReadingReady      bool   `json:"reading_ready"`
	IllustrationReady bool   `json:"illustration_ready"`
	CanResume         bool   `json:"can_resume"`
	StopReason        string `json:"stop_reason,omitempty"`
	SupportReference  string `json:"support_reference,omitempty"`
}

type orderFilesDTO struct {
	TXT string `json:"txt"`
	PNG string `json:"png"`
	PDF string `json:"pdf"`
}

type orderDTO struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"`
	CreatedAt  time.Time       `json:"created_at"`
	Profile    orderProfileDTO `json:"profile"`
	Chart      json.RawMessage `json:"chart"`
	Generation generationDTO   `json:"generation"`
	Files      orderFilesDTO   `json:"files"`
}

func toOrderDTO(v results.OrderView) orderDTO {
	o := v.Order
	t := orderTimeDTO{Kind: o.TimeKind}
	if o.TimeKind == intake.KindKnown {
		accuracy := o.AccuracyMinutes
		t.Value, t.AccuracyMinutes = o.TimeValue, &accuracy
	}
	g := v.Generation
	return orderDTO{
		ID: o.ID, Status: g.Status, CreatedAt: o.CreatedAt.UTC(),
		Profile: orderProfileDTO{Name: o.Name, BirthDate: o.BirthDate,
			Place: orderPlaceDTO{Name: o.Place.Name, Region: o.Place.Region, Country: o.Place.Country}, Time: t},
		Chart: o.Chart,
		Generation: generationDTO{ReadingReady: g.ReadingReady, IllustrationReady: g.IllustrationReady,
			CanResume: g.CanResume, StopReason: g.StopReason, SupportReference: g.SupportReference},
		Files: orderFilesDTO{TXT: v.TXT, PNG: v.PNG, PDF: v.PDF},
	}
}

func handleGetOrder(s *sessions, viewer OrderViewer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok, err := s.resolve(r)
		if err != nil {
			internalError(w, r, s.log, "session resolve failed", err)
			return
		}
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, codeUnauthenticated, detailUnauthenticated)
			return
		}
		view, err := viewer.Order(r.Context(), r.PathValue("id"), p.entitlement.ID)
		if errors.Is(err, orders.ErrNotFound) {
			writeProblem(w, r, http.StatusNotFound, codeNotFound, "Заказ не найден.")
			return
		}
		if err != nil {
			internalError(w, r, s.log, "order read failed", err)
			return
		}
		body, err := json.Marshal(toOrderDTO(view))
		if err != nil {
			internalError(w, r, s.log, "order encode failed", err)
			return
		}
		sum := sha256.Sum256(body)
		etag := `W/"` + hex.EncodeToString(sum[:12]) + `"`
		h := w.Header()
		h.Set("ETag", etag)
		h.Set("Vary", "Cookie")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		h.Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(append(body, '\n'))
	}
}

// sessionKeyed limits by session cookie (falling back to the address), so
// one tab's polling cannot starve others behind the same NAT.
func sessionKeyed(l Limiter, cookie CookieConfig, trustProxy bool, next http.HandlerFunc) http.HandlerFunc {
	if l == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		key := "ip:" + clientIP(r, trustProxy)
		if c, err := r.Cookie(cookie.name()); err == nil && c.Value != "" {
			sum := sha256.Sum256([]byte(c.Value))
			key = "sid:" + hex.EncodeToString(sum[:8])
		}
		if ok, retry := l.Allow(key); !ok {
			w.Header().Set("Retry-After", retryAfterSeconds(retry))
			writeProblem(w, r, http.StatusTooManyRequests, codeRateLimited, "Слишком много запросов подряд. Подожди немного.")
			return
		}
		next(w, r)
	}
}
