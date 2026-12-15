package filter_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/dv-proj/ailter/internal/filter"
)

func TestJSONPreservesStructure(t *testing.T) {
	in := `{"b":1,"a":[{"text":"mail x@y.com \"q\" <ok>"}], "n": 12.50}`
	out := engine(t, "").NewSession().RedactJSON([]byte(in))
	if !json.Valid(out) {
		t.Fatalf("invalid json: %s", out)
	}
	want := `{"b":1,"a":[{"text":"mail [EMAIL_1] \"q\" <ok>"}], "n": 12.50}`
	if string(out) != want {
		t.Errorf("got %s\nwant %s", out, want)
	}
}

// Acceptance 21: key stack and paths.
func TestKeyStackAndPath(t *testing.T) {
	s := engine(t, "").NewSession()
	s.WantItems = true
	in := `{"tags":[{"k":"1"},"x@y.com"],"messages":[{"content":[{"text":"a@b.com"}]}]}`
	s.RedactJSON([]byte(in))
	if len(s.Items) != 2 || s.Items[0].Path != "tags[1]" || s.Items[1].Path != "messages[0].content[0].text" {
		t.Errorf("items: %+v", s.Items)
	}
}

func TestPathSafeKeys(t *testing.T) {
	s := engine(t, "").NewSession()
	s.WantItems = true
	s.RedactJSON([]byte(`{"bob@example.com":"a@b.com","ok":"c@d.com"}`))
	for _, it := range s.Items {
		if strings.Contains(it.Path, "bob") || strings.Contains(it.Path, "example") {
			t.Errorf("value in path %q", it.Path)
		}
	}
}

// Acceptance 22: opaque thinking blocks are byte-identical.
func TestThinkingOpaque(t *testing.T) {
	in := `{"type":"thinking","thinking":"call +7 916 123-45-67","signature":"AKIAIOSFODNN7EXAMPLE"}`
	if out := engine(t, "").NewSession().RedactJSON([]byte(in)); string(out) != in {
		t.Errorf(fmtGotS, out)
	}
}

// Acceptance 23: binary blobs are skipped.
func TestBinarySkip(t *testing.T) {
	b64 := strings.Repeat("QUJD0123+/", 30000) // 300 KB, would match phone/token templates
	in := `{"source":{"type":"base64","media_type":"image/png","data":"` + b64 + `"},"u":"data:image/png;base64,` + b64[:900] + `","t":"x@y.com"}`
	out := string(engine(t, "").NewSession().RedactJSON([]byte(in)))
	want := strings.Replace(in, mailXY, phEmail1, 1)
	if out != want {
		t.Errorf("binary data changed or email missed (len %d vs %d)", len(out), len(want))
	}
	// with skipping off, the blob is scanned
	e := engine(t, `{"json":{"skip_base64_min":0}}`)
	if out := string(e.NewSession().RedactJSON([]byte(`{"data":"` + strings.Repeat("Zm9vYmFyMTIzNDU2Nzg5MGFiY2RlZg", 20) + `"}`))); !strings.Contains(out, tokenMasked) {
		t.Error("skip_base64_min=0 should scan")
	}
}

// Acceptance 24.
func TestSecretKeys(t *testing.T) {
	e := engine(t, "")
	for in, want := range map[string]string{
		`{"db_password":"x1"}`:               `{"db_password":"x1"}`,
		`{"dbPassword":"hunter22"}`:          `{"dbPassword":"[TOKEN_1]"}`,
		`{"api-key":"plain value","a":"b"}`:  `{"api-key":"[TOKEN_1]","a":"b"}`, // "apikey" is a secret key suffix
		pwMasked:                             pwMasked,
		`{"secrets":["hunter22"]}`:           `{"secrets":["hunter22"]}`, // plural is not a secret key
		`{"auth":{"token":"abcd"}}`:          `{"auth":{"token":"[TOKEN_1]"}}`,
		`{"list":{"password":["hunter22"]}}`: `{"list":{"password":["[TOKEN_1]"]}}`,
		`{"password":"mail a@b.com inside"}`: pwMasked,
		`{"model":"a@b.com","role":"user"}`:  `{"model":"a@b.com","role":"user"}`,
	} {
		got := string(e.NewSession().RedactJSON([]byte(in)))
		if got != want {
			t.Errorf("%s\n got  %s\n want %s", in, got, want)
		}
	}
}

// Acceptance 25: embedded JSON (OpenAI function.arguments).
func TestEmbeddedJSON(t *testing.T) {
	in := `{"tool_calls":[{"function":{"name":"f","arguments":"{\"password\":\"hunter22\",\"to\":\"a@b.com\"}"}}]}`
	s := engine(t, "").NewSession()
	s.WantItems = true
	out := s.RedactJSON([]byte(in))
	want := `{"tool_calls":[{"function":{"name":"f","arguments":"{\"password\":\"[TOKEN_1]\",\"to\":\"[EMAIL_1]\"}"}}]}`
	if string(out) != want {
		t.Errorf(fmtGotWantS, out, want)
	}
	if !json.Valid(out) {
		t.Error("invalid outer JSON")
	}
	if len(s.Items) != 2 || s.Items[0].Path != "tool_calls[0].function.arguments>password" {
		t.Errorf("items %+v", s.Items)
	}
	// depth 0 turns the feature off: the string is scanned as text
	e := engine(t, `{"json":{"embedded_depth":0}}`)
	out = e.NewSession().RedactJSON([]byte(`{"arguments":"{\"to\":\"a@b.com\"}"}`))
	if string(out) != `{"arguments":"{\"to\":\"[EMAIL_1]\"}"}` {
		t.Errorf(fmtGotS, out)
	}
	// nested embedded JSON up to the depth
	in = `{"a":"{\"b\":\"{\\\"c\\\":\\\"x@y.com\\\"}\"}"}`
	out = engine(t, "").NewSession().RedactJSON([]byte(in))
	if strings.Contains(string(out), mailXY) || !json.Valid(out) {
		t.Errorf(fmtGotS, out)
	}
}

// Acceptance 26.
func TestIDsUnchanged(t *testing.T) {
	in := `{"content":[{"type":"tool_use","id":"toolu_01A09q90qw90lq917835lq9","name":"x","input":{}},` +
		`{"type":"tool_result","tool_use_id":"toolu_01A09q90qw90lq917835lq9","content":"ok"}]}`
	if out := engine(t, "").NewSession().RedactJSON([]byte(in)); string(out) != in {
		t.Errorf(fmtGotS, out)
	}
}

func TestKeysRedacted(t *testing.T) {
	out := engine(t, "").NewSession().RedactJSON([]byte(`{"a@b.com":1,"x":"a@b.com"}`))
	if string(out) != `{"[EMAIL_1]":1,"x":"[EMAIL_1]"}` {
		t.Errorf(fmtGotS, out)
	}
}

func TestBlockPath(t *testing.T) {
	s := engine(t, `{"modules":{"token":"block"}}`).NewSession()
	s.RedactJSON([]byte(`{"messages":[{"content":"ok"},{"content":[{"text":"key AKIAIOSFODNN7EXAMPLE"}]}]}`))
	if got := s.FirstBlock(); got != "token at messages[1].content[0].text" {
		t.Errorf(fmtGotQ, got)
	}
}

// Acceptance 19 (request side): reserved placeholders.
func TestReservedPlaceholders(t *testing.T) {
	e := engine(t, "")
	s := e.NewSession()
	if got := s.Redact("[PHONE_1] and +7 916 123-45-67"); got != "[PHONE_1] and [PHONE_2]" {
		t.Errorf(fmtGotQ, got)
	}
	s = e.NewSession()
	out := s.RedactJSON([]byte(`{"a":"typed [PHONE_1] [PHONE_3]","b":"call 8 916 123 45 67 or 8 916 123 45 68 or 8 916 123 45 69"}`))
	if want := `{"a":"typed [PHONE_1] [PHONE_3]","b":"call [PHONE_2] or [PHONE_4] or [PHONE_5]"}`; string(out) != want {
		t.Errorf(fmtGotS, out)
	}
}

func TestCacheConsistency(t *testing.T) {
	e := engine(t, "")
	text := "mail ivan@example.com tel +7 916 123-45-67 and more text to pass the cache threshold"
	var first string
	for i := 0; i < 3; i++ {
		got := e.NewSession().Redact(text)
		if i == 0 {
			first = got
		} else if got != first {
			t.Fatalf("cached result differs: %q vs %q", got, first)
		}
	}
	if first != "mail [EMAIL_1] tel [PHONE_1] and more text to pass the cache threshold" {
		t.Errorf(fmtGotQ, first)
	}
	// cache is keyed by the secret flag too
	s := e.NewSession()
	if out := s.RedactJSON([]byte(`{"password":"` + text + `","note":"` + text + `"}`)); !strings.Contains(string(out), `"password":"[TOKEN_1]"`) || !strings.Contains(string(out), "[EMAIL_") {
		t.Errorf(fmtGotS, out)
	}
}

func TestEngineConcurrentSessions(t *testing.T) {
	e := engine(t, `{"cache_mb":1}`)
	in := []byte(`{"messages":[{"content":"mail a@b.com and call +7 916 123-45-67, long enough to be cached"}]}`)
	want := `{"messages":[{"content":"mail [EMAIL_1] and call [PHONE_1], long enough to be cached"}]}`
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if got := string(e.NewSession().RedactJSON(in)); got != want {
					t.Errorf(fmtGotS, got)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// Review 2, item 1: the digits of a fraction or an exponent are not an integer.
func TestJSONNumberTokens(t *testing.T) {
	e := engine(t, "")
	for _, in := range []string{
		`{"lat":55.75581400000000}`,
		`{"r":0.4957052817692873}`,
		`{"x":0.0000000001}`,
		`{"e":1e1234567890}`,
		`{"e":1E+1234567890,"f":2.5e-1234567890}`,
		`[1733923200.1234567890,1.5,1234567890.5,-1234567890123,-79161234567]`,
		`{"a":[0.4957052817692873, 55.75581400000000 ,1e1234567890]}`,
	} {
		if out := string(e.NewSession().RedactJSON([]byte(in))); out != in {
			t.Errorf("%s\n got %s", in, out)
		}
	}
	in := `{"a":[1.5,79161234567,2e10],"b":79161234567}`
	want := `{"a":[1.5,"[PHONE_1]",2e10],"b":"[PHONE_1]"}`
	if out := string(e.NewSession().RedactJSON([]byte(in))); out != want {
		t.Errorf(fmtGotWantS, out, want)
	}
}

func pemBlock(kind string) string {
	return "-----BEGIN " + kind + "-----\n" + strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7abcdefghijkl\n", 12) +
		"-----END " + kind + "-----\n"
}

// Review 2, item 3: a base64-encoded PEM private key is not skipped as a blob.
func TestBase64PEM(t *testing.T) {
	e := engine(t, "")
	enc := base64.StdEncoding.EncodeToString([]byte(pemBlock("PRIVATE KEY")))
	var wrapped strings.Builder // as printed by base64(1): 76 characters per line
	for i := 0; i < len(enc); i += 76 {
		wrapped.WriteString(enc[i:min(i+76, len(enc))])
		wrapped.WriteString("\n")
	}
	for _, v := range []string{enc, strings.TrimRight(enc, "="), wrapped.String()} {
		in, _ := json.Marshal(map[string]any{keyData: v, "tls.key": v, "note": mailXY})
		s := e.NewSession()
		s.WantItems = true
		out := string(s.RedactJSON(in))
		if want := `{"data":"[PRIVATE_KEY_1]","note":"[EMAIL_1]","tls.key":"[PRIVATE_KEY_1]"}`; out != want {
			t.Errorf("got  %.200s\nwant %s", out, want)
		}
		if len(s.Items) != 3 || s.Items[0].Entity != "private_key" || s.Items[0].Path != keyData {
			t.Errorf("items %+v", s.Items)
		}
	}
	// the restorer gives back the encoded blob
	s := e.NewSession()
	s.RedactJSON([]byte(`{"data":"` + enc + `"}`))
	if got := string(s.NewRestorer().RestoreJSON([]byte(`{"text":"[PRIVATE_KEY_1]"}`))); got != `{"text":"`+enc+`"}` {
		t.Errorf("restore: %.80s", got)
	}
	// under a secret key the value stays a token, as before
	if out := string(e.NewSession().RedactJSON([]byte(`{"private_key":"` + enc + `"}`))); out != `{"private_key":"[TOKEN_1]"}` {
		t.Errorf("secret key: %.80s", out)
	}
	// block action applies to the encoded key too
	b := engine(t, `{"modules":{"private_key":"block"}}`).NewSession()
	b.RedactJSON([]byte(`{"items":[{"data":"` + enc + `"}]}`))
	if b.FirstBlock() != "private_key at items[0].data" {
		t.Errorf("block: %q", b.FirstBlock())
	}
	// an encoded certificate and other base64 data are still skipped
	for _, v := range []string{
		base64.StdEncoding.EncodeToString([]byte(pemBlock("CERTIFICATE"))),
		base64.StdEncoding.EncodeToString([]byte(strings.Repeat("plain data, not a key; ", 20))),
	} {
		in := `{"data":"` + v + `"}`
		if out := string(e.NewSession().RedactJSON([]byte(in))); out != in {
			t.Errorf("blob changed: %.80s", out)
		}
	}
}

// Review 2, item 4: a secret name followed by qualifiers is a secret key.
func TestSecretKeyWords(t *testing.T) {
	e := engine(t, "")
	const v = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
	for _, k := range []string{
		"aws_secret_access_key", "AWSSecretAccessKey", "secret_key", "secretKey", "client_secret_value",
		"secret_data", "token_value", "access_token_value", "api_key_value", "private_key_pem",
		"access_key", "signing-key", "secret.key", "x-api-key", "dbPassword", "password_plain",
	} {
		out := string(e.NewSession().RedactJSON([]byte(`{"` + k + `":"` + v + `"}`)))
		if out != `{"`+k+`":"[TOKEN_1]"}` {
			t.Errorf("%s: got %s", k, out)
		}
	}
	for _, k := range []string{
		"token_count", "max_tokens", "tokens_used", "secret_name", "token_type", "secret_id",
		"aws_access_key_id", "secrets", "passwords", "secretary", "tokenizer", "key_value", keyData,
	} {
		in := `{"` + k + `":"correct horse battery staple"}`
		if out := string(e.NewSession().RedactJSON([]byte(in))); out != in {
			t.Errorf("%s: got %s", k, out)
		}
	}
	// a user-configured name gets the qualifiers too
	u := engine(t, `{"json":{"secret_keys":["sessionid"]}}`)
	for k, want := range map[string]string{"session_id": tokenMasked, "session_id_value": tokenMasked,
		"token": "correct horse battery staple", "session_id_count": "correct horse battery staple"} {
		out := string(u.NewSession().RedactJSON([]byte(`{"` + k + `":"correct horse battery staple"}`)))
		if out != `{"`+k+`":"`+want+`"}` {
			t.Errorf("custom %s: got %s", k, out)
		}
	}
}

// Review 2, item 5: skip_keys hold in the request, not in embedded JSON.
func TestSkipKeysEmbedded(t *testing.T) {
	e := engine(t, "")
	in := `{"type":"tool_result","content":[{"type":"text","text":"[{\"id\": 79161234567, \"name\": \"Ivan\", \"role\": \"8 916 123-45-67\"}]"}]}`
	want := `{"type":"tool_result","content":[{"type":"text","text":"[{\"id\": \"[PHONE_1]\", \"name\": \"Ivan\", \"role\": \"[PHONE_2]\"}]"}]}`
	if out := string(e.NewSession().RedactJSON([]byte(in))); out != want {
		t.Errorf(fmtGotWantS, out, want)
	}
	// top level: values under skip keys stay as they are
	in = `{"data":[{"id":"8 916 123-45-67","role":"+7 495 123-45-67","model":"x"}]}`
	if out := string(e.NewSession().RedactJSON([]byte(in))); out != in {
		t.Errorf(fmtGotS, out)
	}
	// opaque keys stay opaque at any depth
	in = `{"arguments":"{\"signature\":\"call 8 916 123-45-67\"}"}`
	if out := string(e.NewSession().RedactJSON([]byte(in))); out != in {
		t.Errorf(fmtGotS, out)
	}
}

const phEmail1 = "[EMAIL_1]"

const toolsBody = `{"model":"m","messages":[{"role":"user","content":"mail user@hots.com"}],` +
	`"tools":[{"name":"Bash","description":"timeout default 120000, max 600000, 1234567890","input_schema":{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","note":"a@b.com \\\" ]}"}}]` +
	`,"functions":[{"x":"c@d.com"}],"functionDeclarations":"e@f.com","function_declarations":{"y":"g@h.com"},"after":"i@j.com"}`

func TestToolDefinitionsSkipped(t *testing.T) {
	out := string(engine(t, "").NewSession().RedactJSON([]byte(toolsBody)))
	want := strings.NewReplacer("user@hots.com", phEmail1, "i@j.com", "[EMAIL_2]").Replace(toolsBody)
	if out != want {
		t.Errorf("got %s\nwant %s", out, want)
	}
}

func TestToolsKeyOnlyAtTopLevel(t *testing.T) {
	out := string(engine(t, "").NewSession().RedactJSON([]byte(`{"messages":[{"tools":"a@b.com"}]}`)))
	if strings.Contains(out, "a@b.com") {
		t.Errorf("nested tools key must be scanned: %s", out)
	}
}

func TestToolDefKeysDocumented(t *testing.T) {
	spec, err := os.ReadFile("../../docs/SPEC.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range filter.ToolDefKeys() {
		if !strings.Contains(string(spec), "`"+k+"`") {
			t.Errorf("SPEC.md does not document %s", k)
		}
	}
}

type replacement struct{ entity, placeholder, value string }

// OnReplace sees every replaced value with its placeholder: plain text, JSON
// strings and an encoded private key (the other call site of the hook).
func TestOnReplace(t *testing.T) {
	e := engine(t, "")
	var got []replacement
	hook := func(en, ph, v string) { got = append(got, replacement{en, ph, v}) }
	s := e.NewSession()
	s.OnReplace = hook
	s.WantItems = true
	s.RedactJSON([]byte(`{"a":"mail x@y.com and x@y.com","b":"tel +7 916 123-45-67"}`))
	if len(s.Items) != 3 || s.Items[0].Placeholder != phEmail1 || s.Items[1].Placeholder != phEmail1 || s.Items[2].Placeholder != "[PHONE_1]" {
		t.Errorf("placeholders of %+v", s.Items)
	}
	want := []replacement{{"email", phEmail1, mailXY}, {"email", phEmail1, mailXY}, {"phone", "[PHONE_1]", "+7 916 123-45-67"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	got = nil
	s = e.NewSession()
	s.OnReplace = hook
	enc := base64.StdEncoding.EncodeToString([]byte(pemBlock("PRIVATE KEY")))
	s.WantItems = true
	s.RedactJSON([]byte(`{"data":"` + enc + `"}`))
	if len(s.Items) != 1 || s.Items[0].Placeholder != "[PRIVATE_KEY_1]" {
		t.Errorf("encoded key item %+v", s.Items)
	}
	if len(got) != 1 || got[0] != (replacement{"private_key", "[PRIVATE_KEY_1]", enc}) {
		t.Errorf("encoded key: %+v", got)
	}
	got = nil
	s = e.NewSession()
	s.OnReplace = hook
	s.RedactText("plain " + mailXY)
	if len(got) != 1 || got[0].placeholder != "[EMAIL_1]" {
		t.Errorf("text: %+v", got)
	}
	e.NewSession().RedactText(mailXY) // no hook: no panic
}
