// Package results assembles the read-only client view of an order: the
// order snapshot, the computed generation status, the accepted text and the
// files (ARCH §14, §15.4): TXT and the PNG from the accepted materials, the
// PDF atlas rendered by artifacts from simple structures assembled here.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package results

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dahaev/lichniy_kosmos/backend/internal/artifacts"
	"github.com/dahaev/lichniy_kosmos/backend/internal/generation"
	"github.com/dahaev/lichniy_kosmos/backend/internal/orders"
)

// File availability (contract FileAvailability).
const (
	FileAvailable   = "available"
	FilePending     = "pending"
	FileUnavailable = "unavailable"
)

// OrderView is the contract Order.
type OrderView struct {
	Order      orders.Order
	Generation generation.Status
	// Files: txt, png, pdf availability.
	TXT, PNG, PDF string
}

// OrderReader reads an owned order; orders.Service satisfies it.
type OrderReader interface {
	Get(ctx context.Context, orderID, entitlementID string) (orders.Order, error)
}

// Blobs reads stored files; artifacts.BlobStore satisfies it.
type Blobs interface {
	Get(sha string) ([]byte, error)
}

// PDFs renders or returns the cached atlas; artifacts.PDFCache satisfies it.
type PDFs interface {
	PDF(ctx context.Context, orderID string, in artifacts.PDFInput) ([]byte, error)
}

// Service builds client views.
type Service struct {
	orders OrderReader
	pool   *pgxpool.Pool
	blobs  Blobs
	pdfs   PDFs
}

// NewService returns the results service.
func NewService(o OrderReader, pool *pgxpool.Pool, blobs Blobs, pdfs PDFs) *Service {
	return &Service{orders: o, pool: pool, blobs: blobs, pdfs: pdfs}
}

// Errors of text and file reads; the order itself exists.
var (
	ErrReadingNotReady = errors.New("results: reading not accepted yet")
	ErrFileNotReady    = errors.New("results: file not ready")
)

// Reading is the contract Reading: the client part of the accepted text.
type Reading = generation.ClientReading

// Reading returns the accepted text of an owned order.
func (s *Service) Reading(ctx context.Context, orderID, entitlementID string) (Reading, error) {
	o, err := s.orders.Get(ctx, orderID, entitlementID)
	if err != nil {
		return Reading{}, err
	}
	doc, ok, err := generation.AcceptedReading(ctx, s.pool, o.ID)
	if err != nil {
		return Reading{}, err
	}
	if !ok {
		return Reading{}, ErrReadingNotReady
	}
	return doc.Client(), nil
}

// File is a downloadable file.
type File struct {
	Name        string
	ContentType string
	Body        []byte
}

// File kinds (contract OrderFileKind).
const (
	KindTXT = "txt"
	KindPNG = "png"
	KindPDF = "pdf"
)

// File returns a file of an owned order.
func (s *Service) File(ctx context.Context, orderID, entitlementID, kind string) (File, error) {
	o, err := s.orders.Get(ctx, orderID, entitlementID)
	if err != nil {
		return File{}, err
	}
	switch kind {
	case KindTXT:
		doc, ok, err := generation.AcceptedReading(ctx, s.pool, o.ID)
		if err != nil {
			return File{}, err
		}
		if !ok {
			return File{}, ErrFileNotReady
		}
		return File{Name: "razbor.txt", ContentType: "text/plain; charset=utf-8",
			Body: artifacts.ReadingText(doc.Summary, chapters(doc), doc.Questions)}, nil
	case KindPNG:
		sha, ok, err := generation.IllustrationBlob(ctx, s.pool, o.ID)
		if err != nil {
			return File{}, err
		}
		if !ok {
			return File{}, ErrFileNotReady
		}
		body, err := s.blobs.Get(sha)
		if err != nil {
			return File{}, err
		}
		return File{Name: "illyustraciya.png", ContentType: "image/png", Body: body}, nil
	case KindPDF:
		body, err := s.pdf(ctx, o)
		if err != nil {
			return File{}, err
		}
		return File{Name: "razbor.pdf", ContentType: "application/pdf", Body: body}, nil
	default:
		return File{}, ErrFileNotReady
	}
}

func chapters(doc generation.ReadingDocument) []artifacts.Chapter {
	out := make([]artifacts.Chapter, len(doc.Sections))
	for i, c := range doc.Sections {
		out[i] = artifacts.Chapter{Key: c.Key, Title: c.Title, Text: c.Text}
	}
	return out
}

// pdf assembles the atlas inputs: the order snapshot, the accepted text and
// the illustration. Without both materials the PDF is not ready (§14).
func (s *Service) pdf(ctx context.Context, o orders.Order) ([]byte, error) {
	doc, ok, err := generation.AcceptedReading(ctx, s.pool, o.ID)
	if err != nil {
		return nil, err
	}
	sha, okPNG, err := generation.IllustrationBlob(ctx, s.pool, o.ID)
	if err != nil {
		return nil, err
	}
	if !ok || !okPNG {
		return nil, ErrFileNotReady
	}
	png, err := s.blobs.Get(sha)
	if err != nil {
		return nil, err
	}
	in := artifacts.PDFInput{
		OrderID: o.ID, CreatedAt: o.CreatedAt,
		Name: o.Name, BirthDate: o.BirthDate, TimeKind: o.TimeKind, TimeValue: o.TimeValue, AccuracyMinutes: o.AccuracyMinutes,
		PlaceName: o.Place.Name, PlaceRegion: o.Place.Region, PlaceCountry: o.Place.Country,
		Latitude: o.Place.Latitude, Longitude: o.Place.Longitude, TimeZone: o.Place.TimeZone,
		Chart: o.Chart, Summary: doc.Summary, Chapters: chapters(doc), Questions: doc.Questions, Illustration: png,
	}
	return s.pdfs.PDF(ctx, o.ID, in)
}

// Order returns the view of an order owned by entitlementID; orders.ErrNotFound otherwise.
func (s *Service) Order(ctx context.Context, orderID, entitlementID string) (OrderView, error) {
	o, err := s.orders.Get(ctx, orderID, entitlementID)
	if err != nil {
		return OrderView{}, err
	}
	st, err := generation.StatusOf(ctx, s.pool, o.ID)
	if err != nil {
		return OrderView{}, err
	}
	v := OrderView{Order: o, Generation: st}
	v.TXT, v.PNG, v.PDF = files(st)
	return v, nil
}

// files maps the status to file availability (contract OrderFiles): TXT
// with the accepted text, PNG with the illustration, PDF when both exist
// (it is rendered lazily on the first download, §14).
func files(st generation.Status) (txt, png, pdf string) {
	waiting := FilePending
	if st.Status == generation.StatusCalculated || st.Status == generation.StatusFailedRetryable ||
		st.Status == generation.StatusNeedsReview && st.StopReason == "review" {
		waiting = FileUnavailable
	}
	txt, png, pdf = waiting, waiting, waiting
	if st.ReadingReady {
		txt = FileAvailable
	}
	if st.IllustrationReady {
		png = FileAvailable
	}
	if st.ReadingReady && st.IllustrationReady {
		pdf = FileAvailable
	}
	return txt, png, pdf
}
