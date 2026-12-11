package filter_test

import (
	"bytes"
	"strings"
	"testing"
)

func TestRestoreJSON(t *testing.T) {
	s := engine(t).NewSession()
	s.Redact("mail ivan@example.com")
	rs := s.NewRestorer()
	got := string(rs.RestoreJSON([]byte(`{"content":[{"type":"text","text":"write to [EMAIL_1], not [EMAIL_9]"}]}`)))
	want := `{"content":[{"type":"text","text":"write to ivan@example.com, not [EMAIL_9]"}]}`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestRestoreInnerJSONEscaping(t *testing.T) {
	s := engine(t).NewSession()
	s.Redact(`password = ab\cdefghij`)
	rs := s.NewRestorer()
	got := string(rs.RestoreJSON([]byte(`{"partial_json":"{\"p\":\"[TOKEN_1]\"}"}`)))
	// inner JSON string must stay valid after substitution
	if !strings.Contains(got, `\"p\":\"ab\\\\cdefghij\"`) {
		t.Errorf("got %s", got)
	}
}

func TestRestoreStreamSplit(t *testing.T) {
	s := engine(t).NewSession()
	s.Redact("ivan@example.com")
	rs := s.NewRestorer()
	in := "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"to [EMA\"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"IL_1] ok [\"}}\n\n" +
		"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"
	var out bytes.Buffer
	if err := rs.Stream(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	want := "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"to \"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ivan@example.com ok \"}}\n\n" +
		"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"[\"}}\n\n" +
		"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}
