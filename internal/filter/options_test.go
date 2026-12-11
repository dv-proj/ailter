package filter

import "testing"

func TestPlaceholderRepeatedToken(t *testing.T) {
	for _, f := range []string{"[{LABEL}_{N}_{LABEL}]", "[{LABEL}_{N}_{N}]"} {
		if err := ValidatePlaceholder(f); err == nil {
			t.Errorf("%q accepted", f)
		}
	}
}

func TestPlaceholderNeedsSeparator(t *testing.T) {
	if err := ValidatePlaceholder("<{LABEL}{N}>"); err == nil {
		t.Error("adjacent tokens accepted")
	}
	if err := ValidatePlaceholder("[{LABEL}_{N}]"); err != nil {
		t.Error(err)
	}
}
