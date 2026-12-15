package proxy_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/config"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/netx"
	"github.com/dv-proj/ailter/internal/proxy"
	"github.com/dv-proj/ailter/internal/replog"
	"github.com/dv-proj/ailter/internal/testcfg"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// env is a proxy in front of a recording fake upstream.
type env struct {
	t        *testing.T
	proxy    *httptest.Server
	mu       sync.Mutex
	upBodies []string
	logs     *bytes.Buffer
	respond  func(w http.ResponseWriter, body string)
}

func (e *env) upstreamBodies() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.upBodies...)
}

type setup struct {
	cfg     string
	eng     *filter.Engine
	mutate  func(*proxy.Options)
	respond func(w http.ResponseWriter, body string)
}

func newEnv(t *testing.T, s setup) *env {
	t.Helper()
	e := &env{t: t, logs: &bytes.Buffer{}, respond: s.respond}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.mu.Lock()
		e.upBodies = append(e.upBodies, string(b))
		e.mu.Unlock()
		if e.respond != nil {
			e.respond(w, string(b))
		}
	}))
	t.Cleanup(up.Close)
	u, _ := url.Parse(up.URL)
	eng := s.eng
	if eng == nil {
		c, err := config.Parse([]byte(testcfg.AllModules(s.cfg)))
		if err != nil {
			t.Fatal(err)
		}
		if eng, err = c.Engine(nil); err != nil {
			t.Fatal(err)
		}
	}
	d := config.Default()
	o := proxy.Options{Upstream: u, Engine: eng, Restore: true,
		MaxBody: int64(d.MaxBodyMB) << 20, ScanTimeout: time.Duration(d.ScanTimeoutMS) * time.Millisecond,
		Log: slog.New(slog.NewTextHandler(&lockedWriter{w: e.logs}, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	if s.mutate != nil {
		s.mutate(&o)
	}
	e.proxy = httptest.NewServer(proxy.New(o))
	t.Cleanup(e.proxy.Close)
	return e
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func (e *env) post(path, ct, body string) (*http.Response, string) {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.proxy.URL+path, strings.NewReader(body))
	if ct != "" {
		req.Header.Set(hdrContentType, ct)
	}
	return e.do(req)
}

func (e *env) do(req *http.Request) (*http.Response, string) {
	e.t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestForwardAndRestore(t *testing.T) {
	e := newEnv(t, setup{respond: func(w http.ResponseWriter, body string) {
		w.Header().Set(hdrContentType, mimeJSON)
		var m map[string]string
		_ = json.Unmarshal([]byte(body), &m)
		_ = json.NewEncoder(w).Encode(map[string]string{"echo": m["m"]})
	}})
	resp, body := e.post(pathMessages, mimeJSON, `{"m":"hi a@b.com"}`)
	if got := e.upstreamBodies(); len(got) != 1 || got[0] != `{"m":"hi [EMAIL_1]"}` {
		t.Errorf(fmtUpstreamGot, got)
	}
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"echo":"hi a@b.com"}` {
		t.Errorf(fmtStatusBody, resp.StatusCode, body)
	}
	if !strings.Contains(e.logs.String(), "outcome=forwarded") {
		t.Errorf(fmtLogS, e.logs.String())
	}
}

func TestPlainTextBody(t *testing.T) {
	e := newEnv(t, setup{})
	e.post("/x", mimePlain, mailRaw)
	if got := e.upstreamBodies(); len(got) != 1 || got[0] != mailMasked {
		t.Errorf("got %q", got)
	}
}

// Acceptance 27.
func TestBlock(t *testing.T) {
	secret := "AKIAIOSFODNN7EXAMPLE"
	e := newEnv(t, setup{cfg: cfgTokenBlock})
	resp, body := e.post(pathMessages, mimeJSON,
		`{"messages":[{"content":"x"},{"content":[{"text":"key `+secret+`"}]}]}`)
	if resp.StatusCode != http.StatusForbidden || resp.Header.Get(hdrAilter) != "blocked" {
		t.Fatalf("status %d header %q", resp.StatusCode, resp.Header.Get(hdrAilter))
	}
	var got struct {
		Type  string `json:"type"`
		Error struct {
			Type     string   `json:"type"`
			Message  string   `json:"message"`
			Entities []string `json:"entities"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err, body)
	}
	if got.Type != "error" || got.Error.Type != "ailter_blocked" || len(got.Error.Entities) != 1 || got.Error.Entities[0] != "token" ||
		got.Error.Message != vocab.ProductName+": request blocked: token at messages[1].content[0].text" {
		t.Errorf("body %s", body)
	}
	if len(e.upstreamBodies()) != 0 {
		t.Error(msgUpstreamHit)
	}
	if strings.Contains(body, secret) || strings.Contains(e.logs.String(), secret) || strings.Contains(e.logs.String(), "AKIA") {
		t.Errorf("value leaked:\nbody=%s\nlogs=%s", body, e.logs.String())
	}
	if !strings.Contains(e.logs.String(), "outcome=blocked") {
		t.Errorf(fmtLogS, e.logs.String())
	}
}

type fakeModule struct {
	name string
	find func(string) []filter.Match
}

func (f fakeModule) Name() string                 { return f.name }
func (f fakeModule) Find(s string) []filter.Match { return f.find(s) }

func fakeEngine(t *testing.T, find func(string) []filter.Match) *filter.Engine {
	e, err := filter.NewEngine([]filter.Rule{{Mod: fakeModule{"fake", find}, Label: "FAKE", Action: filter.ActionRedact, Priority: 50}}, filter.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// Acceptance 28.
func TestPanicIs500(t *testing.T) {
	eng := fakeEngine(t, func(s string) []filter.Match { panic("boom: " + s) })
	e := newEnv(t, setup{eng: eng})
	resp, body := e.post("/x", mimeJSON, `{"m":"secretvalue"}`)
	if resp.StatusCode != http.StatusInternalServerError || resp.Header.Get(hdrAilter) != "error" || !strings.Contains(body, `"ailter_error"`) {
		t.Errorf(fmtStatusBody, resp.StatusCode, body)
	}
	if len(e.upstreamBodies()) != 0 {
		t.Error(msgUpstreamHit)
	}
	if strings.Contains(e.logs.String(), "secretvalue") || strings.Contains(body, "secretvalue") {
		t.Error("panic value leaked")
	}
}

// Acceptance 29.
func TestScanTimeoutIs503(t *testing.T) {
	eng := fakeEngine(t, func(s string) []filter.Match { time.Sleep(30 * time.Millisecond); return nil })
	e := newEnv(t, setup{eng: eng, mutate: func(o *proxy.Options) { o.ScanTimeout = time.Millisecond }})
	resp, _ := e.post("/x", mimeJSON, `{"a":"one","b":"two"}`)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf(fmtStatus, resp.StatusCode)
	}
	if len(e.upstreamBodies()) != 0 {
		t.Error(msgUpstreamHit)
	}
}

// Acceptance 30.
func TestRejectedBodies(t *testing.T) {
	e := newEnv(t, setup{})

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte(`{"a":"b"}`))
	zw.Close()
	req, _ := http.NewRequest(http.MethodPost, e.proxy.URL+"/x", &gz)
	req.Header.Set(hdrContentType, mimeJSON)
	req.Header.Set("Content-Encoding", "gzip")
	if resp, _ := e.do(req); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("gzip: %d", resp.StatusCode)
	}

	if resp, _ := e.post("/x", "application/octet-stream", "ab\xff\xfecd"); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("utf8: %d", resp.StatusCode)
	}

	var mp bytes.Buffer
	mw := multipart.NewWriter(&mp)
	fw, _ := mw.CreateFormFile("f", "f.txt")
	fw.Write([]byte("a@b.com"))
	mw.Close()
	if resp, _ := e.post("/x", mw.FormDataContentType(), mp.String()); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("multipart: %d", resp.StatusCode)
	}

	big := strings.Repeat("a", 65<<20)
	req, _ = http.NewRequest(http.MethodPost, e.proxy.URL+"/x", strings.NewReader(big))
	req.Header.Set(hdrContentType, mimePlain)
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Errorf("65 MiB: %v", err)
	} else {
		resp.Body.Close()
		if resp.StatusCode != http.StatusRequestEntityTooLarge {
			t.Errorf("65 MiB: %d", resp.StatusCode)
		}
	}
	// chunked body without Content-Length, also over the limit
	e2 := newEnv(t, setup{mutate: func(o *proxy.Options) { o.MaxBody = 1 << 10 }})
	req, _ = http.NewRequest(http.MethodPost, e2.proxy.URL+"/x", io.MultiReader(strings.NewReader(strings.Repeat("a", 4096))))
	req.Header.Set(hdrContentType, mimePlain)
	if resp, _ := e2.do(req); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("chunked: %d", resp.StatusCode)
	}
	if len(e.upstreamBodies()) != 0 || len(e2.upstreamBodies()) != 0 {
		t.Error("upstream received a rejected request")
	}
}

// Acceptance 31.
func TestDryRun(t *testing.T) {
	e := newEnv(t, setup{cfg: cfgTokenBlock, mutate: func(o *proxy.Options) { o.DryRun = true }})
	body := `{"m":"a@b.com AKIAIOSFODNN7EXAMPLE"}`
	resp, _ := e.post("/x", mimeJSON, body)
	if resp.StatusCode != http.StatusOK {
		t.Errorf(fmtStatus, resp.StatusCode)
	}
	if got := e.upstreamBodies(); len(got) != 1 || got[0] != body {
		t.Errorf(fmtUpstreamGot, got)
	}
	logs := e.logs.String()
	if !strings.Contains(logs, "outcome=dry_run") || !strings.Contains(logs, "would_block") {
		t.Errorf(fmtLogS, logs)
	}
}

// Acceptance 32.
func TestHealth(t *testing.T) {
	e := newEnv(t, setup{})
	resp, err := http.Get(e.proxy.URL + wire.HealthPath)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(b)) != wire.HealthBody {
		t.Errorf(fmtStatusBody, resp.StatusCode, b)
	}
	if len(e.upstreamBodies()) != 0 {
		t.Error("health was forwarded")
	}
}

func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"" + e + "\"}}\n\n")
	}
	b.WriteString("event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
	return b.String()
}

// Acceptance 20: custom placeholder format end to end, split over SSE deltas.
func TestCustomPlaceholderEndToEnd(t *testing.T) {
	e := newEnv(t, setup{
		cfg: `{"placeholder":"<<{LABEL}-{N}>>"}`,
		respond: func(w http.ResponseWriter, body string) {
			w.Header().Set(hdrContentType, "text/event-stream")
			fl := w.(http.Flusher)
			for _, ev := range []string{"mail <<EM", "AIL-", "1>> ok"} {
				io.WriteString(w, sse(ev)[:strings.Index(sse(ev), "event: content_block_stop")])
				fl.Flush()
			}
			io.WriteString(w, sse()) // the stop event
		},
	})
	_, body := e.post("/x", mimeJSON, `{"m":"to ivan@example.com"}`)
	if got := e.upstreamBodies(); len(got) != 1 || got[0] != `{"m":"to <<EMAIL-1>>"}` {
		t.Errorf(fmtUpstreamGot, got)
	}
	if !strings.Contains(body, `"text":"ivan@example.com ok"`) || strings.Contains(body, "<<EMAIL") {
		t.Errorf("response:\n%s", body)
	}
}

// Acceptance 34: a JSON response larger than the limit is passed through complete.
func TestLargeJSONResponseNotTruncated(t *testing.T) {
	payload := `{"text":"[EMAIL_1] ` + strings.Repeat("x", 8000) + `"}`
	e := newEnv(t, setup{
		mutate: func(o *proxy.Options) { o.MaxBody = 4096 },
		respond: func(w http.ResponseWriter, body string) {
			w.Header().Set(hdrContentType, mimeJSON)
			io.WriteString(w, payload)
		},
	})
	_, body := e.post("/x", mimeJSON, `{"m":"a@b.com"}`)
	if body != payload {
		t.Errorf("body differs: len %d vs %d", len(body), len(payload))
	}
	if !strings.Contains(e.logs.String(), "level=WARN") {
		t.Errorf("no warning logged: %s", e.logs.String())
	}
}

func TestSSEOpaqueThinkingEndToEnd(t *testing.T) {
	e := newEnv(t, setup{respond: func(w http.ResponseWriter, body string) {
		w.Header().Set(hdrContentType, "text/event-stream")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"[EMAIL_1]\"}}\n\n")
	}})
	_, body := e.post("/x", mimeJSON, `{"m":"a@b.com"}`)
	if !strings.Contains(body, `"thinking":"[EMAIL_1]"`) {
		t.Errorf("thinking restored: %s", body)
	}
}

func TestAuditEndToEnd(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sub/audit.jsonl"
	mk := func() *env {
		aw, err := audit.New(path, 50, true, true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { aw.Close() })
		c, _ := config.Parse([]byte(testcfg.AllModules("")))
		eng, _ := c.Engine(aw.FingerprintFunc())
		return newEnv(t, setup{eng: eng, mutate: func(o *proxy.Options) { o.Audit = aw }})
	}
	e := mk()
	e.post(pathMessages, mimeJSON, bodyCallPhone)
	e.post(pathMessages, mimeJSON, `{"messages":[{"content":"x"},{"content":"again +7 916 123-45-67"}]}`)
	e.post(pathMessages, mimeJSON, `{"messages":[{"content":"nothing here"}]}`)
	recs := readAudit(t, path)
	if len(recs) != 2 {
		t.Fatalf("records: %d (no record without findings)", len(recs))
	}
	if recs[0].Items[0].FP == "" || recs[0].Items[0].FP != recs[1].Items[0].FP {
		t.Errorf("fp: %+v %+v", recs[0].Items, recs[1].Items)
	}
	if recs[1].Items[0].Path != "messages[1].content" || recs[0].Outcome != audit.OutcomeForwarded || recs[0].Findings["phone"] != 1 {
		t.Errorf("record: %+v", recs[1])
	}
	e2 := mk() // "restart": a new key
	e2.post(pathMessages, mimeJSON, bodyCallPhone)
	recs = readAudit(t, path)
	if len(recs) != 3 || recs[2].Items[0].FP == recs[0].Items[0].FP {
		t.Errorf("fp after restart: %+v", recs)
	}
	raw := readFile(t, path)
	// "916 1" has a space, so it cannot match a part of a hex fingerprint by chance
	for _, v := range []string{"916 1", "123-45-67", "+7"} {
		if strings.Contains(raw, v) {
			t.Errorf("audit file contains %q:\n%s", v, raw)
		}
	}
}

func TestReplacementsEndToEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ailter.replacements.log")
	mk := func(rw *replog.Writer, dry bool) *env {
		return newEnv(t, setup{cfg: cfgTokenBlock, mutate: func(o *proxy.Options) { o.Replacements = rw; o.DryRun = dry }})
	}
	rw, err := replog.New(path, 1, 1, func(v string) string { return "fp" + strconv.Itoa(len(v)) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rw.Close() })
	e := mk(rw, false)
	body := `{"messages":[{"content":"call +7 916 123-45-67"},{"content":"again +7 916 123-45-67 and mail a@b.com"}]}`
	e.post(pathMessages, mimeJSON, body)
	e.post(pathMessages, mimeJSON, body) // the same history again: written once
	want := []string{"fp16:phone:[PHONE_1]:+7 916 123-45-67", "fp7:email:[EMAIL_1]:a@b.com"}
	if got := strings.Split(strings.TrimSpace(readFile(t, path)), "\n"); !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
	// block actions and dry_run are written too
	e = mk(rw, false)
	if resp, _ := e.post(pathMessages, mimeJSON, `{"m":"key AKIAIOSFODNN7EXAMPLE"}`); resp.StatusCode != http.StatusForbidden {
		t.Errorf(fmtStatus, resp.StatusCode)
	}
	mk(rw, true).post(pathMessages, mimeJSON, `{"m":"mail c@d.com"}`)
	out := readFile(t, path)
	for _, w := range []string{":token:[TOKEN_1]:AKIAIOSFODNN7EXAMPLE\n", ":email:[EMAIL_1]:c@d.com\n"} {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in:\n%s", w, out)
		}
	}
}

func TestReplacementsOffWritesNothing(t *testing.T) {
	e := newEnv(t, setup{})
	e.post(pathMessages, mimeJSON, bodyCallPhone)
	if got := e.upstreamBodies(); len(got) != 1 || strings.Contains(got[0], "916") {
		t.Fatalf(fmtUpstreamGot, got)
	}
	// a nil writer is a no-op, and the proxy runs without one
	var rw *replog.Writer
	e = newEnv(t, setup{mutate: func(o *proxy.Options) { o.Replacements = rw }})
	e.post(pathMessages, mimeJSON, bodyCallPhone)
}

func TestReplacementsSameCodeAsAuditFingerprint(t *testing.T) {
	dir := t.TempDir()
	aw, err := audit.New(filepath.Join(dir, "audit.jsonl"), 1, true, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = aw.Close() })
	rpath := filepath.Join(dir, "r.log")
	rw, err := replog.New(rpath, 1, 1, aw.FingerprintFunc())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rw.Close() })
	c, _ := config.Parse([]byte(testcfg.AllModules("")))
	eng, _ := c.Engine(aw.FingerprintFunc())
	e := newEnv(t, setup{eng: eng, mutate: func(o *proxy.Options) { o.Audit, o.Replacements = aw, rw }})
	e.post(pathMessages, mimeJSON, bodyCallPhone)
	item := readAudit(t, filepath.Join(dir, "audit.jsonl"))[0].Items[0]
	fp := item.FP
	if item.PH != "[PHONE_1]" {
		t.Errorf("audit item %+v", item)
	}
	if want := fp + ":phone:" + item.PH + ":+7 916 123-45-67\n"; readFile(t, rpath) != want {
		t.Errorf("replacements %q, want %q", readFile(t, rpath), want)
	}
}

type countingRT struct {
	mu    sync.Mutex
	calls int
}

func (c *countingRT) RoundTrip(r *http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return http.DefaultTransport.RoundTrip(r)
}

func TestTransportOption(t *testing.T) {
	rt := &countingRT{}
	e := newEnv(t, setup{mutate: func(o *proxy.Options) { o.Transport = rt }})
	resp, err := http.Post(e.proxy.URL+"/v1/x", mimePlain, strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if rt.calls != 1 {
		t.Errorf("custom transport used %d times", rt.calls)
	}
}

// A failing dial (bind to a missing interface) is a 502 and nothing is sent.
func TestBindKillSwitch(t *testing.T) {
	tr, err := netx.New(netx.Options{Proxy: "none", Bind: "nonexistent-vpn0"})
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, setup{mutate: func(o *proxy.Options) { o.Transport = tr }})
	resp, err := http.Post(e.proxy.URL+"/v1/x", mimePlain, strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d", resp.StatusCode)
	}
	if n := len(e.upstreamBodies()); n != 0 {
		t.Errorf("upstream got %d requests", n)
	}
}

func TestToolDefinitionsIntactEndToEnd(t *testing.T) {
	const tools = `"tools":[{"name":"Bash","description":"timeout default 120000, max 600000","input_schema":{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object"}}]`
	e := newEnv(t, setup{respond: func(w http.ResponseWriter, _ string) {
		w.Header().Set(hdrContentType, mimeJSON)
		_, _ = w.Write([]byte(`{"text":"got [EMAIL_1]"}`))
	}})
	in := `{"model":"m","messages":[{"role":"user","content":"mail user@hots.com INN 6697769752"}],` + tools + `}`
	_, body := e.post(pathMessages, mimeJSON, in)
	got := e.upstreamBodies()
	if len(got) != 1 || !strings.Contains(got[0], tools) || strings.Contains(got[0], "user@hots.com") {
		t.Errorf(fmtUpstreamGot, got)
	}
	if strings.TrimSpace(body) != `{"text":"got user@hots.com"}` {
		t.Errorf("body: %s", body)
	}
}
