package generation

import "testing"

func TestCompute(t *testing.T) {
	const id = "0193a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"
	tests := []struct {
		name  string
		steps Steps
		want  Status
	}{
		{"disabled", Steps{false, StateQueued, StatePending}, Status{Status: StatusCalculated}},
		{"just created", Steps{true, StateQueued, StatePending}, Status{Status: StatusQueued}},
		{"writing", Steps{true, StateRunning, StatePending}, Status{Status: StatusWriting}},
		{"illustrating", Steps{true, StateSucceeded, StateQueued}, Status{Status: StatusIllustrating, ReadingReady: true}},
		{"illustration running", Steps{true, StateSucceeded, StateRunning}, Status{Status: StatusIllustrating, ReadingReady: true}},
		{"ready", Steps{true, StateSucceeded, StateSucceeded}, Status{Status: StatusReady, ReadingReady: true, IllustrationReady: true}},
		{"reading failed", Steps{true, StateFailedRetryable, StatePending}, Status{Status: StatusFailedRetryable}},
		{"illustration failed", Steps{true, StateSucceeded, StateFailedRetryable}, Status{Status: StatusFailedRetryable, ReadingReady: true}},
		{"paused", Steps{true, StatePaused, StatePending}, Status{Status: StatusNeedsReview, StopReason: "paused"}},
		{"review", Steps{true, StateNeedsReview, StatePending},
			Status{Status: StatusNeedsReview, StopReason: "review", SupportReference: "LK-2E3F4A5B"}},
		{"review after text", Steps{true, StateSucceeded, StateNeedsReview},
			Status{Status: StatusNeedsReview, StopReason: "review", SupportReference: "LK-2E3F4A5B", ReadingReady: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compute(id, tt.steps); got != tt.want {
				t.Errorf("Compute = %+v, want %+v", got, tt.want)
			}
		})
	}
}
