package filter_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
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
		t.Errorf("got %s", out)
	}
}

// Acceptance 23: binary blobs are skipped.
func TestBinarySkip(t *testing.T) {
	b64 := strings.Repeat("QUJD0123+/", 30000) // 300 KB, would match phone/token templates
	in := `{"source":{"type":"base64","media_type":"image/png","data":"` + b64 + `"},"u":"data:image/png;base64,` + b64[:900] + `","t":"x@y.com"}`
	out := string(engine(t, "").NewSession().RedactJSON([]byte(in)))
	want := strings.Replace(in, "x@y.com", "[EMAIL_1]", 1)
	if out != want {
		t.Errorf("binary data changed or email missed (len %d vs %d)", len(out), len(want))
	}
	// with skipping off, the blob is scanned
	e := engine(t, `{"json":{"skip_base64_min":0}}`)
	if out := string(e.NewSession().RedactJSON([]byte(`{"data":"` + strings.Repeat("Zm9vYmFyMTIzNDU2Nzg5MGFiY2RlZg", 20) + `"}`))); !strings.Contains(out, "[TOKEN_1]") {
		t.Error("skip_base64_min=0 should scan")
	}
}

// Acceptance 24.
func TestSecretKeys(t *testing.T) {
	e := engine(t, "")
	for in, want := range map[string]string{
		`{"db_password":"x1"}`:               `{"db_password":"x1"}`,
		`{"dbPassword":"hunter22"}`:          `{"dbPassword":"[TOKEN_1]"}`,
		`{"api-key":"plain value","a":"b"}`:  `{"api-key":"plain value","a":"b"}`, // "apikey" is a secret key suffix
		`{"password":"[TOKEN_1]"}`:           `{"password":"[TOKEN_1]"}`,
		`{"secrets":["hunter22"]}`:           `{"secrets":["hunter22"]}`, // plural is not a secret key
		`{"auth":{"token":"abcd"}}`:          `{"auth":{"token":"[TOKEN_1]"}}`,
		`{"list":{"password":["hunter22"]}}`: `{"list":{"password":["[TOKEN_1]"]}}`,
		`{"password":"mail a@b.com inside"}`: `{"password":"[TOKEN_1]"}`,
		`{"model":"a@b.com","role":"user"}`:  `{"model":"a@b.com","role":"user"}`,
	} {
		got := string(e.NewSession().RedactJSON([]byte(in)))
		if in == `{"api-key":"plain value","a":"b"}` {
			want = `{"api-key":"[TOKEN_1]","a":"b"}`
		}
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
		t.Errorf("got  %s\nwant %s", out, want)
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
		t.Errorf("got %s", out)
	}
	// nested embedded JSON up to the depth
	in = `{"a":"{\"b\":\"{\\\"c\\\":\\\"x@y.com\\\"}\"}"}`
	out = engine(t, "").NewSession().RedactJSON([]byte(in))
	if strings.Contains(string(out), "x@y.com") || !json.Valid(out) {
		t.Errorf("got %s", out)
	}
}

// Acceptance 26.
func TestIDsUnchanged(t *testing.T) {
	in := `{"content":[{"type":"tool_use","id":"toolu_01A09q90qw90lq917835lq9","name":"x","input":{}},` +
		`{"type":"tool_result","tool_use_id":"toolu_01A09q90qw90lq917835lq9","content":"ok"}]}`
	if out := engine(t, "").NewSession().RedactJSON([]byte(in)); string(out) != in {
		t.Errorf("got %s", out)
	}
}

func TestKeysRedacted(t *testing.T) {
	out := engine(t, "").NewSession().RedactJSON([]byte(`{"a@b.com":1,"x":"a@b.com"}`))
	if string(out) != `{"[EMAIL_1]":1,"x":"[EMAIL_1]"}` {
		t.Errorf("got %s", out)
	}
}

func TestBlockPath(t *testing.T) {
	s := engine(t, `{"modules":{"token":"block"}}`).NewSession()
	s.RedactJSON([]byte(`{"messages":[{"content":"ok"},{"content":[{"text":"key AKIAIOSFODNN7EXAMPLE"}]}]}`))
	if got := s.FirstBlock(); got != "token at messages[1].content[0].text" {
		t.Errorf("got %q", got)
	}
}

// Acceptance 19 (request side): reserved placeholders.
func TestReservedPlaceholders(t *testing.T) {
	e := engine(t, "")
	s := e.NewSession()
	if got := s.Redact("[PHONE_1] and +7 916 123-45-67"); got != "[PHONE_1] and [PHONE_2]" {
		t.Errorf("got %q", got)
	}
	s = e.NewSession()
	out := s.RedactJSON([]byte(`{"a":"typed [PHONE_1] [PHONE_3]","b":"call 8 916 123 45 67 or 8 916 123 45 68 or 8 916 123 45 69"}`))
	if want := `{"a":"typed [PHONE_1] [PHONE_3]","b":"call [PHONE_2] or [PHONE_4] or [PHONE_5]"}`; string(out) != want {
		t.Errorf("got %s", out)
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
		t.Errorf("got %q", first)
	}
	// cache is keyed by the secret flag too
	s := e.NewSession()
	if out := s.RedactJSON([]byte(`{"password":"` + text + `","note":"` + text + `"}`)); !strings.Contains(string(out), `"password":"[TOKEN_1]"`) || !strings.Contains(string(out), "[EMAIL_") {
		t.Errorf("got %s", out)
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
					t.Errorf("got %s", got)
					return
				}
			}
		}()
	}
	wg.Wait()
}
