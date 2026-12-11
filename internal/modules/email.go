package modules

import "ai-filter/internal/filter"

func Email() filter.Module {
	return &regexModule{
		name:     "email",
		patterns: []pat{p(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`, nil)},
	}
}
