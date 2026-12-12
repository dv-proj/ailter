package filter_test

import (
	"testing"

	"github.com/dv-proj/ailter/internal/filter"
)

func TestPlaceholderRepeatedToken(t *testing.T) {
	for _, f := range []string{"[{LABEL}_{N}_{LABEL}]", "[{LABEL}_{N}_{N}]"} {
		if err := filter.ValidatePlaceholder(f); err == nil {
			t.Errorf("%q accepted", f)
		}
	}
}

func TestPlaceholderNeedsSeparator(t *testing.T) {
	if err := filter.ValidatePlaceholder("<{LABEL}{N}>"); err == nil {
		t.Error("adjacent tokens accepted")
	}
	if err := filter.ValidatePlaceholder("[{LABEL}_{N}]"); err != nil {
		t.Error(err)
	}
}
