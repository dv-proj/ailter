package modules_test

import (
	"strings"
	"testing"
)

func TestQuotedSecretWithSpaces(t *testing.T) {
	run(t, "", []tc{
		{`DB_PASSWORD="correct horse battery staple"`, `DB_PASSWORD="[TOKEN_1]"`},
		{`password: 'Tr0ub4dor&3 extra'`, `password: '[TOKEN_1]'`},
	})
}

func TestURLCredsPasswordWithAt(t *testing.T) {
	run(t, "", []tc{
		{`postgres://admin:p@ssw0rd@localhost/x`, `postgres://[CREDS_1]@localhost/x`},
	})
}

func TestHostUnderscoreLabel(t *testing.T) {
	run(t, `{"modules":{"module_host":{"params":{"hosts":["corp.example.com"]}}}}`, []tc{
		{`_ldap._tcp.corp.example.com`, `[HOST_1]`},
	})
}

func TestEscapedQuotesKeyValue(t *testing.T) {
	run(t, "", []tc{
		{`{\"password\": \"hunter22abc\"}`, `{\"password\": \"[TOKEN_1]\"}`},
	})
}

func TestCustomLiteralSpaces(t *testing.T) {
	run(t, `{"custom":[{"name":"author","label":"AUTHOR","literals":["Ivan Petrov"]}]}`, []tc{
		{"Ivan\nPetrov and Ivan  Petrov and Ivan Petrov", "[AUTHOR_1] and [AUTHOR_2] and [AUTHOR_3]"},
	})
}

func TestEmailNotRemoteUser(t *testing.T) {
	run(t, "", []tc{
		{`git@github.com:org/repo.git`, `git@github.com:org/repo.git`},
		{`ssh://git@github.com/org/repo.git`, `ssh://git@github.com/org/repo.git`},
		{`mail a@b.com: hi`, `mail [EMAIL_1]: hi`},
		{`bob@example.com:please reply`, `[EMAIL_1]:please reply`},
		{`git@host:~/repo`, `git@host:~/repo`},
	})
}

func TestPrefixedUnderscoreTokens(t *testing.T) {
	run(t, "", []tc{
		{"k gsk_" + strings.Repeat("aB3dE5", 8) + " z", "k [TOKEN_1] z"},
		{"dop_v1_" + strings.Repeat("0a1b2c3d", 8), tokenMasked},
		{"get_user_profile_settings_value_name_long", "get_user_profile_settings_value_name_long"},
		{"gsk_short", "gsk_short"},
	})
}

func TestCGNATNotMasked(t *testing.T) {
	run(t, "", []tc{
		{"100.64.0.1 and 100.127.255.254", "100.64.0.1 and 100.127.255.254"},
		{"100.128.0.1", "[IP_1]"},
	})
}

func TestRUContextWordBoundary(t *testing.T) {
	run(t, "", []tc{
		{"winner 7707083893", "winner [PHONE_1]"},
		{"ИНН 7707083893", "ИНН [INN_1]"},
		{"inn: 7707083893", "inn: [INN_1]"},
	})
}
