package filter_test

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

// mixedText returns about n bytes of code, logs and prose with a few findings.
func mixedText(n int) string {
	lines := []string{
		"func handle(ctx context.Context, req *Request) (*Response, error) {",
		"\tif err := validate(req.Payload); err != nil { return nil, fmt.Errorf(\"validate: %w\", err) }",
		"2026-12-11T10:15:00Z INFO worker-3 job finished in 120ms",
		"The quick brown fox jumps over the lazy dog, version v1.22.333 of the service.",
		"-    old := computeSomethingExpensive(a, b, c) // see https://example.com/docs",
		"+    next := computeSomethingExpensive(a, b, c, d) // retries = 3",
		"Contact: ivan.petrov@example.com or call +7 (916) 123-45-67 about order 4521",
		"export const config = { retries: 3, timeout: 5000, endpoint: '/api/v1/items' };",
	}
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		b.WriteString(lines[i%len(lines)])
		b.WriteByte('\n')
	}
	return b.String()
}

func BenchmarkScanText1MiB(b *testing.B) {
	e := engine(b, `{"cache_mb":0}`)
	text := mixedText(1 << 20)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.NewSession().Redact(text)
	}
}

func BenchmarkRedactJSONAgent(b *testing.B) {
	body, err := os.ReadFile("testdata/agent_request.json")
	if err != nil {
		b.Fatal(err)
	}
	e := engine(b, "")
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ { // after the first iteration, strings come from the cache
		e.NewSession().RedactJSON(body)
	}
}

func BenchmarkRedactJSONAgentCold(b *testing.B) {
	body, err := os.ReadFile("testdata/agent_request.json")
	if err != nil {
		b.Fatal(err)
	}
	e := engine(b, `{"cache_mb":0}`)
	b.SetBytes(int64(len(body)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.NewSession().RedactJSON(body)
	}
}

func BenchmarkStreamRestore(b *testing.B) {
	s := engine(b, "").NewSession()
	s.Redact("ivan@example.com")
	rs := s.NewRestorer()
	var in strings.Builder
	for i := 0; i < 200; i++ {
		in.WriteString(delta("text_delta", "text", "some words and [EMA"))
		in.WriteString(delta("text_delta", "text", "IL_1] more words "))
	}
	in.WriteString(stop)
	data := in.String()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := rs.Stream(strings.NewReader(data), io.Discard); err != nil {
			b.Fatal(err)
		}
	}
	_ = bytes.MinRead
}
