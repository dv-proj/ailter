package modules

import "github.com/dv-proj/ailter/internal/filter"

// Card: 13-19 digit numbers that pass the Luhn check.
func buildCard(any) (filter.Module, error) {
	return &regexModule{
		name: string(Card),
		patterns: []pat{p(`\b\d(?:[ -]?\d){12,18}\b`, func(s string) bool {
			d := digits(s)
			if len(d) < 13 || len(d) > 19 {
				return false
			}
			sum := 0
			for i, alt := 0, false; i < len(d); i++ {
				v := d[len(d)-1-i]
				if alt {
					if v *= 2; v > 9 {
						v -= 9
					}
				}
				sum += v
				alt = !alt
			}
			return sum%10 == 0
		})},
		prefilt: func(t string) bool { return denseDigits(t, 13, 25) },
		wins:    func(t string) []window { return buildWindows(t, denseAnchors(t, 13, 25), 40) },
	}, nil
}
