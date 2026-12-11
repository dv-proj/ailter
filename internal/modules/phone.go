package modules

import "ai-filter/internal/filter"

// minPhoneDigits is the shortest digit sequence treated as a phone number.
const minPhoneDigits = 6

// Phone: any sequence of at least 6 digits, optionally separated by spaces
// and punctuation (- ( ) . , / \ _ +), e.g. "+7 (916) 123-45-67", "12-34-56".
// Deliberately aggressive: dates like 2026-12-11 match too.
func Phone() filter.Module {
	return &regexModule{
		name: "phone",
		patterns: []pat{p(`[+(]{0,2}\d(?:[ \t().,/\\_+-]{0,3}\d)*`,
			func(s string) bool { return len(digits(s)) >= minPhoneDigits }),
		},
	}
}
