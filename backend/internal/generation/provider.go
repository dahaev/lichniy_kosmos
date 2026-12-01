package generation

import (
	"context"
	"encoding/json"
	"fmt"
)

// Call purposes (generation.provider_calls.purpose).
const (
	PurposeReading      = "reading"
	PurposeExpansion    = "expansion"
	PurposeIllustration = "illustration"
)

// Request is one provider call. It carries only calculated chart facts and
// what earlier calls of the same order produced: never a name, birth data,
// place, code or id (§13.5).
type Request struct {
	Purpose string
	Facts   json.RawMessage
	// Draft is the short document an expansion call extends.
	Draft json.RawMessage
	// VisualConcept is the accepted reading's concept for the illustration.
	VisualConcept string
	// PriorCalls counts earlier calls of the step (any outcome); a real
	// provider ignores it, MockProvider scenarios fail only the first one.
	PriorCalls int
}

// Provider is the one generation provider interface (decision 42, §13.9):
// a raw answer, a classified *Refusal, or any other error, which means the
// outcome is unknown and the call may have been paid for.
type Provider interface {
	Name() string
	Model() string
	Generate(ctx context.Context, req Request) ([]byte, error)
}

// RefusalKind classifies a definite provider refusal without a result (§13.4).
type RefusalKind int

const (
	// RefusalRateLimited: an explicit 429 without exhausted quota; one
	// automatic retry after a pause, then failed_retryable.
	RefusalRateLimited RefusalKind = iota + 1
	// RefusalDefinitive: 400/404/422; failed_retryable until the owner
	// requeues the step.
	RefusalDefinitive
	// RefusalConfig: 401/403/402, quota or balance; global queue pause.
	RefusalConfig
)

// Refusal is a classified provider refusal: the call surely produced
// nothing and cost nothing.
type Refusal struct {
	Kind RefusalKind
	Code string
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("generation: provider refused (%s)", r.Code)
}
