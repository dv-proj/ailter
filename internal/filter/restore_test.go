package filter_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestRestoreJSON(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("mail ivan@example.com")
	rs := s.NewRestorer()
	got := string(rs.RestoreJSON([]byte(`{"content":[{"type":"text","text":"write to [EMAIL_1], not [EMAIL_9], [email_1], EMAIL_1"}]}`)))
	want := `{"content":[{"type":"text","text":"write to ivan@example.com, not [EMAIL_9], [email_1], EMAIL_1"}]}`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestRestoreKeysAndOpaque(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("mail ivan@example.com")
	rs := s.NewRestorer()
	got := string(rs.RestoreJSON([]byte(`{"[EMAIL_1]":"x","thinking":"about [EMAIL_1]","signature":"[EMAIL_1]","text":"[EMAIL_1]"}`)))
	want := `{"ivan@example.com":"x","thinking":"about [EMAIL_1]","signature":"[EMAIL_1]","text":"ivan@example.com"}`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestRestoreInnerJSONEscaping(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact(`password = ab\cdefghij`)
	rs := s.NewRestorer()
	got := string(rs.RestoreJSON([]byte(`{"partial_json":"{\"p\":\"[TOKEN_1]\"}"}`)))
	// inner JSON string must stay valid after substitution
	if !strings.Contains(got, `\"p\":\"ab\\\\cdefghij\"`) {
		t.Errorf("got %s", got)
	}
}

func delta(typ, key, text string) string {
	return "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"" + typ + "\",\"" + key + "\":\"" + text + "\"}}\n\n"
}

const stop = "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"

func TestRestoreStreamSplit(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("ivan@example.com")
	rs := s.NewRestorer()
	in := delta("text_delta", "text", "to [EMA") + delta("text_delta", "text", "IL_1] ok [") + stop
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	want := delta("text_delta", "text", "to ") + delta("text_delta", "text", "ivan@example.com ok ") +
		delta("text_delta", "text", "[") + stop
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

// Acceptance 33: a placeholder split over 3 deltas; thinking is not restored.
func TestRestoreThreeDeltasAndThinking(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("ivan@example.com")
	rs := s.NewRestorer()
	in := delta("text_delta", "text", "a [EM") + delta("text_delta", "text", "AIL") + delta("text_delta", "text", "_1] b") + stop +
		delta("thinking_delta", "thinking", "see [EMAIL_1]") + delta("signature_delta", "signature", "[EMAIL_1]") + stop
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, `"text":"ivan@example.com b"`) || !strings.Contains(got, `"text":"a "`) {
		t.Errorf("text not restored:\n%s", got)
	}
	if !strings.Contains(got, `"thinking":"see [EMAIL_1]"`) || !strings.Contains(got, `"signature":"[EMAIL_1]"`) {
		t.Errorf("thinking was restored:\n%s", got)
	}
}

// Acceptance 19 (response side) and 20 (custom format, split restore).
func TestRestoreOnlyIssued(t *testing.T) {
	s := engine(t, "").NewSession()
	if got := s.Redact("[PHONE_1] and +7 916 123-45-67"); got != "[PHONE_1] and [PHONE_2]" {
		t.Fatal(got)
	}
	got := string(s.NewRestorer().RestoreJSON([]byte(`{"text":"[PHONE_1] [PHONE_2]"}`)))
	if got != `{"text":"[PHONE_1] +7 916 123-45-67"}` {
		t.Errorf("got %s", got)
	}
}

func TestCustomPlaceholderStream(t *testing.T) {
	s := engine(t, `{"placeholder":"<<{LABEL}-{N}>>"}`).NewSession()
	if got := s.Redact("mail ivan@example.com"); got != "mail <<EMAIL-1>>" {
		t.Fatal(got)
	}
	rs := s.NewRestorer()
	in := delta("text_delta", "text", "to <<EMA") + delta("text_delta", "text", "IL-") + delta("text_delta", "text", "1>> and <") + stop
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, `ivan@example.com and `) || strings.Contains(got, "<<EMAIL") {
		t.Errorf("got:\n%s", got)
	}
}

func TestHeldSuffixIsBounded(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("a@b.com")
	rs := s.NewRestorer()
	// "[" far from the end must not be held back
	in := delta("text_delta", "text", "[ and a long text that follows the bracket here")
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != in {
		t.Errorf("got %q", out.String())
	}
}

func TestRestoreStreamRepeatedFirstByte(t *testing.T) {
	s := engine(t, `{"placeholder":"<<{LABEL}-{N}>>"}`).NewSession()
	s.Redact("ivan@example.com")
	rs := s.NewRestorer()
	in := delta("text_delta", "text", "to <<") + delta("text_delta", "text", "EMAIL-1>> x") + stop
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ivan@example.com x") || strings.Contains(out.String(), "<<") {
		t.Errorf("got:\n%s", out.String())
	}
}

func TestSecretKeyCoversPartlyMatchedValue(t *testing.T) {
	e := engine(t, `{"modules":{"url_creds":"redact"}}`)
	got := string(e.NewSession().RedactJSON([]byte(`{"password":"postgres://u:pw1234567@db.example.com/app?x=1"}`)))
	if strings.Contains(got, "db.example.com") || strings.Contains(got, "app") {
		t.Errorf("part of a secret value is left in clear: %s", got)
	}
}

func TestRescanKeepsPriorityOrder(t *testing.T) {
	got := engine(t, "").NewSession().Redact("sk-ant-abcdefghij1234567890-----BEGIN PRIVATE KEY-----")
	if got != "[TOKEN_1][PRIVATE_KEY_1]" {
		t.Errorf("got %q", got)
	}
}

func TestJSONNumbersAndSecretKeyBase64(t *testing.T) {
	e := engine(t, "")
	got := string(e.NewSession().RedactJSON([]byte(`{"card":4111111111111111,"n":12,"f":1234567890.5,"t":[1,2]}`)))
	if got != `{"card":"[CARD_1]","n":12,"f":1234567890.5,"t":[1,2]}` {
		t.Errorf("numbers: %s", got)
	}
	blob := strings.Repeat("aB3dE6gH", 40)
	got = string(e.NewSession().RedactJSON([]byte(`{"private_key":"` + blob + `","data":"` + blob + `"}`)))
	if strings.Contains(got, `"private_key":"`+blob) || !strings.Contains(got, `"data":"`+blob) {
		t.Errorf("secret key before base64 skip: %.80s", got)
	}
}

func respEvent(typ, key, frag string) string {
	b, _ := json.Marshal(frag)
	return "event: " + typ + "\ndata: {\"type\":\"" + typ + "\",\"item_id\":\"msg_1\",\"" + key + "\":" + string(b) + "}\n\n"
}

// Review 2, item 2: the Responses API (Codex CLI) streams text and tool-call
// arguments in the string "delta".
func TestRestoreResponsesAPIDelta(t *testing.T) {
	const text, args = "response.output_text.delta", "response.function_call_arguments.delta"
	done := "event: response.completed\ndata: {\"type\":\"response.completed\"}\n\n"
	for _, c := range []struct {
		name  string
		in    string
		want  []string
		avoid []string
	}{
		{"text, 2 events", respEvent(text, "delta", "to [EMA") + respEvent(text, "delta", "IL_1] ok") + done,
			[]string{respEvent(text, "delta", "to ") + respEvent(text, "delta", "ivan@example.com ok") + done}, nil},
		{"text, 3 events", respEvent(text, "delta", "a [EM") + respEvent(text, "delta", "AIL") + respEvent(text, "delta", "_1] b") + done,
			[]string{respEvent(text, "delta", "ivan@example.com b")}, []string{"[EM", "AIL"}},
		{"arguments, 2 events", respEvent(args, "delta", `{"to":"[EMA`) + respEvent(args, "delta", `IL_1]","p":"[TOK`) +
			respEvent(args, "delta", `EN_1]"}`) + done,
			[]string{`"delta":"ivan@example.com\",\"p\":\""`,
				`"delta":"ab\\\\cdefghij\"}"`}, []string{"[EMA", "[TOK"}},
		{"held text flushed before done", respEvent(text, "delta", "x [") +
			respEvent("response.output_text.done", "text", "x [") + done,
			[]string{respEvent(text, "delta", "x ") + respEvent(text, "delta", "[") +
				respEvent("response.output_text.done", "text", "x [")}, nil},
		{"done events restored whole", respEvent("response.output_text.done", "text", "to [EMAIL_1]") +
			respEvent("response.function_call_arguments.done", "arguments", `{"p":"[TOKEN_1]"}`),
			[]string{`"text":"to ivan@example.com"`, `"arguments":"{\"p\":\"ab\\\\cdefghij\"}"`}, nil},
		{"other events unaffected", respEvent("response.output_item.added", "delta", "[EMAIL_1] [") +
			respEvent("response.refusal.delta", "delta", "no [EMAIL_1]"),
			[]string{respEvent("response.output_item.added", "delta", "ivan@example.com [") +
				respEvent("response.refusal.delta", "delta", "no ivan@example.com")}, nil},
	} {
		s := engine(t, "").NewSession()
		s.Redact(`ivan@example.com password = ab\cdefghij`)
		var out bytes.Buffer
		if err := s.NewRestorer().Stream(strings.NewReader(c.in), &out); err != nil {
			t.Fatal(err)
		}
		got := out.String()
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %q\ngot:\n%s", c.name, w, got)
			}
		}
		for _, a := range c.avoid {
			if strings.Contains(got, a) {
				t.Errorf("%s: left %q\ngot:\n%s", c.name, a, got)
			}
		}
	}
}

// Chat Completions keeps its object "delta": the strings inside are carried by their own keys.
func TestRestoreChatCompletionsDelta(t *testing.T) {
	s := engine(t, "").NewSession()
	s.Redact("ivan@example.com")
	in := "data: {\"choices\":[{\"delta\":{\"content\":\"to [EMA\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"IL_1] ok\"}}]}\n\ndata: [DONE]\n\n"
	var out bytes.Buffer
	if err := s.NewRestorer().Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, `"content":"ivan@example.com ok"`) || strings.Contains(got, "[EMA") {
		t.Errorf("got:\n%s", got)
	}
}
