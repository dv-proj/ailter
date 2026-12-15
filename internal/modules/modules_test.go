package modules_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/testcfg"
)

func engine(t *testing.T, cfg string) *filter.Engine {
	t.Helper()
	c, err := config.Parse([]byte(testcfg.AllModules(cfg)))
	if err != nil {
		t.Fatal(err)
	}
	e, err := c.Engine(nil)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

type tc struct{ in, want string }

func run(t *testing.T, cfg string, cases []tc) {
	t.Helper()
	e := engine(t, cfg)
	for _, c := range cases {
		if got := e.NewSession().Redact(c.in); got != c.want {
			t.Errorf("%q\n got  %q\n want %q", c.in, got, c.want)
		}
	}
}

// Acceptance 5: all former TestRedact cases pass unchanged.
func TestRedact(t *testing.T) {
	run(t, "", []tc{
		{"call +7 (916) 123-45-67 now", "call [PHONE_1] now"},
		{"call 8 916 123 45 67", "call [PHONE_1]"},
		{"mail me: ivan.petrov@example.com", "mail me: [EMAIL_1]"},
		{"key ghp_abcdefghijklmnopqrstuvwxyz0123456789", "key [TOKEN_1]"},
		{"AKIAIOSFODNN7EXAMPLE", tokenMasked},
		{"password = hunter2hunter2", "password = [TOKEN_1]"},
		{"Authorization: Bearer abcdefghijklmnopqrstuvwx", "Authorization: Bearer [TOKEN_1]"},
		{cardText, "card [CARD_1]"},
		{"order 1234567890123", "order [PHONE_1]"}, // fails Luhn, still 6+ digits
		{"version 1.2.3 on 12345", "version 1.2.3 on 12345"},
		{"tel 12-34-56", "tel 12-34-56"}, // fewer than 9 digits
		{"date 2026-12-11", "date 2026-12-11"},
		{"+7 912.345.67.89", "+7 912.345.67.89"}, // a dot does not join digits
		{"+7 912 345-67-89", phoneMasked},
		{idLongText, idLongMasked},
		{"id aBcDeFgHiJkLmNoPqRsTuVwXyZaBcDeFgH end", idLongMasked},
		{"id a1b2c3d4e5f6g7h8i9j0k1 end", idLongMasked},
		{"short ABCDEFGH and snake_case_identifier_that_is_long", "short ABCDEFGH and snake_case_identifier_that_is_long"},
		{"a@b.com and a@b.com and c@d.org", "[EMAIL_1] and [EMAIL_1] and [EMAIL_2]"},
	})
}

func TestBlock(t *testing.T) {
	e := engine(t, `{"modules":{"token":"block"}}`)
	s := e.NewSession()
	s.Redact("AKIAIOSFODNN7EXAMPLE")
	if len(s.Blocked) != 1 || s.Blocked[0] != "token" {
		t.Errorf("blocked=%v", s.Blocked)
	}
}

// Acceptance 6, 7.
func TestPrivateKeyAndURLCreds(t *testing.T) {
	run(t, "", []tc{
		{"-----BEGIN OPENSSH PRIVATE KEY-----\nabc", "[PRIVATE_KEY_1]"},
		{"a -----BEGIN RSA PRIVATE KEY-----\nMIIB\n-----END RSA PRIVATE KEY----- b", "a [PRIVATE_KEY_1] b"},
		{"-----BEGIN PRIVATE KEY-----\nxx\n-----END PRIVATE KEY-----\n-----BEGIN PRIVATE KEY-----\nyy", "[PRIVATE_KEY_1]\n[PRIVATE_KEY_2]"},
		{"postgres://admin:s3cr3t@db.internal:5432/x", "postgres://[CREDS_1]@db.internal:5432/x"},
		{"https://example.com/path and http://user@host/", "https://example.com/path and http://user@host/"},
	})
}

// Acceptance 8.
func TestIBAN(t *testing.T) {
	run(t, "", []tc{
		{"DE89 3704 0044 0532 0130 00", "[IBAN_1]"},
		{"DE89370400440532013000", "[IBAN_1]"},
		{"DE88 3704 0044 0532 0130 00", "DE[PHONE_1]"}, // bad checksum: no IBAN, still a phone
	})
}

// Acceptance 9.
func TestRUIDs(t *testing.T) {
	run(t, "", []tc{
		{"ИНН 7707083893", "ИНН [INN_1]"},
		{"7707083893", phoneMasked},
		{"СНИЛС 112-233-445 95", "СНИЛС [SNILS_1]"},
		{"112-233-445 95", phoneMasked},
		{"паспорт 45 04 123456", "паспорт [PASSPORT_1]"},
		{"ИНН 7707083894", "ИНН [PHONE_1]"}, // bad checksum
		{"ИНН физлица 500100732259", "ИНН физлица [INN_1]"},
	})
	run(t, `{"modules":{"ru_inn":{"params":{"require_context":false}}}}`, []tc{
		{"7707083893", "[INN_1]"},
	})
}

// Acceptance 10.
func TestIP(t *testing.T) {
	run(t, "", []tc{
		{"server 8.8.8.8", "server [IP_1]"},
		{"127.0.0.1:8080", "127.0.0.1:8080"},
		{"192.168.1.10", "192.168.1.10"},
		{"2001:db8::1", "2001:db8::1"},
		{"std::vector<int>", "std::vector<int>"},
		{"v6 2606:4700:4700::1111 end", "v6 [IP_1] end"},
		{"time 10:30:00 ok", "time 10:30:00 ok"},
	})
	run(t, `{"modules":{"ip":{"params":{"v6":false}}}}`, []tc{{"v6 2606:4700:4700::1111", "v6 2606:4700:4700::1111"}})
}

// Acceptance 11.
func TestTokenFormats(t *testing.T) {
	run(t, "", []tc{
		{"AIzaSyA-1234567890abcdefghijklmnopqrstu", tokenMasked},
		{"bot 123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsawQ end", "bot [TOKEN_1] end"},
		{"sk_live_abcdefghijklmnop1234", tokenMasked},
		{"glpat-abcdefghijklmnopqrst", tokenMasked},
		{"AccountKey=" + strings.Repeat("Ab1+", 12) + "==", "AccountKey=[TOKEN_1]"},
		{"Authorization: Basic dXNlcjpwYXNzd29yZA==", "Authorization: Basic [TOKEN_1]"},
		{"a basic configuration here", "a basic configuration here"},
		{"https://hooks.slack.com/services/T000/B000/XXXXXXXX", tokenMasked},
	})
}

// Acceptance 12.
func TestKeyValue(t *testing.T) {
	run(t, "", []tc{
		{"const token = req.headers.authorization", "const token = req.headers.authorization"},
		{`token = "abc123xyz789"`, `token = "[TOKEN_1]"`},
		{"password = getPassword(user)", "password = getPassword(user)"},
		{"secret: ${SECRET_VALUE}", "secret: ${SECRET_VALUE}"},
		{"api_key=abcdefghijkl", "api_key=[TOKEN_1]"},
	})
}

// Acceptance 13.
func TestGenericChecks(t *testing.T) {
	run(t, "", []tc{
		{"AbstractSingletonProxyFactoryBeanImpl", "AbstractSingletonProxyFactoryBeanImpl"},
		{"AAAAAAAAAAAAAAAAAAAAAAAA", "AAAAAAAAAAAAAAAAAAAAAAAA"},
	})
	run(t, `{"modules":{"token":{"params":{"generic":false}}}}`, []tc{
		{idLongText, idLongText},
	})
}

// Acceptance 14.
func TestExclusions(t *testing.T) {
	sha := "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	uuid := "123e4567-e89b-12d3-abcd-426614174000"
	run(t, "", []tc{
		{"commit " + sha, "commit " + sha},
		{"id " + uuid, "id " + uuid},
	})
	run(t, `{"exclude":[]}`, []tc{{"id " + uuid, "id 123e4567-e89b-12d3-abcd-[PHONE_1]"}})
	run(t, `{"exclude":["iso_date","semver"]}`, []tc{
		{"date 2026-12-11 v1.22.333", "date 2026-12-11 v1.22.333"},
	})
}

// Acceptance 15.
func TestCustom(t *testing.T) {
	run(t, `{"custom":[{"name":"client","label":"CLIENT","literals":["Acme Corp","Ivan Petrov"]}]}`, []tc{
		{"hello acme corp!", "hello [CLIENT_1]!"},
		{"AcmeCorporation Acme Corporation", "AcmeCorporation Acme Corporation"},
		{"Ivan Petrov and ivan petrov", "[CLIENT_1] and [CLIENT_2]"},
	})
	run(t, `{"custom":[{"name":"client","literals":["Acme Corp"],"case_sensitive":true}]}`, []tc{
		{"acme corp / Acme Corp", "acme corp / [CLIENT_1]"},
	})
	run(t, `{"custom":[{"name":"fio","literals":["Иван Петров"]}]}`, []tc{
		{"у Иван Петров есть", "у [FIO_1] есть"},
		{"НеИван Петровский", "НеИван Петровский"},
	})
	run(t, `{"custom":[{"name":"project","patterns":["\\bPRJ-[0-9]{4}\\b","id=(\\d{3})x"],"action":"block","priority":95}]}`, []tc{
		{"see PRJ-1234 id=555x", "see [PROJECT_1] id=[PROJECT_2]x"},
	})
}

// Acceptance 16, 17.
func TestResolution(t *testing.T) {
	run(t, "", []tc{
		{"192.168.1.10 555-123-4567", "192.168.1.10 [PHONE_1]"},
		{cardText, "card [CARD_1]"},
	})
}

// Acceptance 18.
func TestAllow(t *testing.T) {
	run(t, `{"allow":["re:^\\+7 ?800.*"]}`, []tc{
		{"+7 800 555-35-35", "+7 800 555-35-35"},
		{"+7 800 555-35-35 and +7 916 123-45-67", "+7 800 555-35-35 and [PHONE_1]"},
	})
	run(t, `{"allow":["support@mycompany.com"],"modules":{"phone":{"allow":["8 800 100 20 30"]}}}`, []tc{
		{"Support@MyCompany.com other@x.org", "Support@MyCompany.com [EMAIL_1]"},
		{"8-800-100-20-30 and 1234567890", "8-800-100-20-30 and [PHONE_1]"},
	})
}

func TestPriorityOverride(t *testing.T) {
	run(t, `{"modules":{"phone":{"priority":99}}}`, []tc{{cardText, "card [PHONE_1]"}})
	run(t, `{"modules":{"phone":{"label":"TEL"},"email":"off"}}`, []tc{{"a@b.com 123456789", "a@b.com [TEL_1]"}})
	run(t, `{"modules":{"phone":{"params":{"min_digits":7}}}}`, []tc{{"123456 x 1234567", "123456 x [PHONE_1]"}})
}

func TestModuleHost(t *testing.T) {
	cfg := `{"modules":{"module_host":{"params":{"hosts":["my-secret-place.xyz","*.corp"],"except":["pub.corp"]}}}}`
	run(t, cfg, []tc{
		{"module gitlab.my-secret-place.xyz/team/app", "module [HOST_1]/team/app"},
		{"GOPRIVATE=*.my-secret-place.xyz", "GOPRIVATE=*.[HOST_1]"},
		{"a.my-secret-place.xyz b.my-secret-place.xyz a.my-secret-place.xyz a.MY-SECRET-PLACE.xyz", "[HOST_1] [HOST_2] [HOST_1] [HOST_3]"},
		{"my-secret-place.xyz.evil.com and xmy-secret-place.xyz", "my-secret-place.xyz.evil.com and xmy-secret-place.xyz"},
		{"see git.my-secret-place.xyz.", "see [HOST_1]."},
		{"x git.int.corp y wiki.pub.corp z", "x [HOST_1] y wiki.pub.corp z"},
		{"plain.example.org stays", "plain.example.org stays"},
	})
	run(t, "", []tc{{"gitlab.my-secret-place.xyz", "gitlab.my-secret-place.xyz"}}) // no hosts: no-op
	if _, err := config.Parse([]byte(`{"modules":{"module_host":{"params":{"hosts":["xyz"]}}}}`)); err == nil {
		if _, err := mustConfig(`{"modules":{"module_host":{"params":{"hosts":["xyz"]}}}}`).Engine(nil); err == nil {
			t.Error("bare TLD without *. must be rejected")
		}
	}
}

func mustConfig(s string) *config.Config {
	c, err := config.Parse([]byte(s))
	if err != nil {
		panic(err)
	}
	return c
}

func TestCatalogueDocs(t *testing.T) {
	for _, s := range modules.Catalogue() {
		if s.Doc == "" || strings.ContainsAny(s.Doc, "\u2014\u2013") {
			t.Errorf("%s: Doc is empty or has a dash", s.Name)
		}
		if s.ExampleParams != nil {
			if _, err := json.Marshal(s.ExampleParams()); err != nil {
				t.Errorf("%s: %v", s.Name, err)
			}
		}
	}
	for _, n := range modules.ExclusionNames() {
		if _, err := modules.BuildExclusion(n); err != nil {
			t.Errorf("%v", err)
		}
	}
}
