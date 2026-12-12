package proxy

import (
	"testing"

	"github.com/dv-proj/ailter/internal/audit"
)

func TestErrorKindOutcome(t *testing.T) {
	if ErrorKindBlocked.outcome() != audit.OutcomeBlocked || ErrorKindError.outcome() != audit.OutcomeError {
		t.Errorf("outcomes: %q, %q", ErrorKindBlocked.outcome(), ErrorKindError.outcome())
	}
}
