package filter_test

import (
	"encoding/json"
	"strings"
	"testing"

	"ai-filter/internal/filter"
	"ai-filter/internal/modules"
)

func engine(t *testing.T) *filter.Engine {
	e := filter.NewEngine()
	for _, n := range modules.Names() {
		m, err := modules.New(n)
		if err != nil {
			t.Fatal(err)
		}
		e.Add(m, filter.ActionRedact)
	}
	return e
}

func TestRedact(t *testing.T) {
	cases := []struct{ in, want string }{
		{"call +7 (916) 123-45-67 now", "call [PHONE_1] now"},
		{"call 8 916 123 45 67", "call [PHONE_1]"},
		{"mail me: ivan.petrov@example.com", "mail me: [EMAIL_1]"},
		{"key ghp_abcdefghijklmnopqrstuvwxyz0123456789", "key [TOKEN_1]"},
		{"AKIAIOSFODNN7EXAMPLE", "[TOKEN_1]"},
		{"password = hunter2hunter2", "password = [TOKEN_1]"},
		{"Authorization: Bearer abcdefghijklmnopqrstuvwx", "Authorization: Bearer [TOKEN_1]"},
		{"card 4111 1111 1111 1111", "card [CARD_1]"},
		{"order 1234567890123", "order [PHONE_1]"}, // fails Luhn, still 6+ digits
		{"version 1.2.3 on 12345", "version 1.2.3 on 12345"},
		{"tel 12-34-56", "tel [PHONE_1]"},
		{"date 2026-12-11", "date [PHONE_1]"},
		{"id ABCDEFGHIJKLMNOPQRSTUVWXYZ end", "id [TOKEN_1] end"},
		{"id aBcDeFgHiJkLmNoPqRsTuVwXyZaBcDeFgH end", "id [TOKEN_1] end"},
		{"id a1b2c3d4e5f6g7h8i9j0k1 end", "id [TOKEN_1] end"},
		{"short ABCDEFGH and snake_case_identifier_that_is_long", "short ABCDEFGH and snake_case_identifier_that_is_long"},
		{"a@b.com and a@b.com and c@d.org", "[EMAIL_1] and [EMAIL_1] and [EMAIL_2]"},
	}
	for _, c := range cases {
		if got := engine(t).NewSession().Redact(c.in); got != c.want {
			t.Errorf("%q\n got  %q\n want %q", c.in, got, c.want)
		}
	}
}

func TestJSONPreservesStructure(t *testing.T) {
	in := `{"b":1,"a":[{"text":"mail x@y.com \"q\" <ok>"}], "n": 12.50}`
	out := engine(t).NewSession().RedactJSON([]byte(in))
	if !json.Valid(out) {
		t.Fatalf("invalid json: %s", out)
	}
	want := `{"b":1,"a":[{"text":"mail [EMAIL_1] \"q\" <ok>"}], "n": 12.50}`
	if string(out) != want {
		t.Errorf("got %s\nwant %s", out, want)
	}
	if strings.Contains(string(out), "x@y.com") {
		t.Error("leak")
	}
}

func TestBlock(t *testing.T) {
	e := filter.NewEngine()
	m, _ := modules.New("token")
	e.Add(m, filter.ActionBlock)
	s := e.NewSession()
	s.Redact("AKIAIOSFODNN7EXAMPLE")
	if len(s.Blocked) != 1 || s.Blocked[0] != "token" {
		t.Errorf("blocked=%v", s.Blocked)
	}
}
