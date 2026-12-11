package modules_test

import "testing"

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
	})
}
