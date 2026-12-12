// Package proxy is a reverse proxy that filters request bodies before they
// leave the machine. The request side is fail-closed: whatever goes wrong,
// the original body is never forwarded.
package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/filter"
)

// HealthPath is answered locally and never forwarded.
const HealthPath = "/_ailter/health"

// Options configure the proxy.
type Options struct {
	Upstream    *url.URL
	Engine      *filter.Engine
	Log         *slog.Logger
	Restore     bool
	DryRun      bool
	MaxBody     int64             // request body limit; also the limit for restoring a JSON response
	ScanTimeout time.Duration     // time budget to scan one request
	Audit       *audit.Writer     // may be nil
	Transport   http.RoundTripper // outbound transport; nil = http.DefaultTransport
	Stats       *Stats            // request counters; may be nil
}

type restorerKey struct{}

type scanResult struct {
	out  []byte
	sess *filter.Session
}

type reqError struct {
	status int
	msg    string
}

func (e *reqError) Error() string { return e.msg }

// New builds the proxy handler.
func New(o Options) http.Handler {
	if o.Log == nil {
		o.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if o.MaxBody <= 0 {
		o.MaxBody = 64 << 20
	}
	if o.ScanTimeout <= 0 {
		o.ScanTimeout = 3 * time.Second
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(o.Upstream)
			r.Out.Host = o.Upstream.Host
			r.Out.Header.Del("Accept-Encoding") // let Transport negotiate and decode gzip itself
		},
		ModifyResponse: func(resp *http.Response) error { return restoreResponse(resp, &o) },
		FlushInterval:  -1, // stream SSE immediately
		Transport:      o.Transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if !errors.Is(err, context.Canceled) { // the client went away: not an upstream failure
				o.Stats.fail()
			}
			o.Log.Warn("upstream error", "method", r.Method, "path", r.URL.Path, "err", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == HealthPath {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"status":"ok"}`)
			return
		}
		if r.Body == nil || r.Body == http.NoBody {
			rp.ServeHTTP(w, r)
			return
		}
		id := newReqID()
		start := time.Now()
		raw, res, err := scan(w, r, &o)
		if err != nil {
			o.Stats.request()
			o.Stats.fail()
			status, msg := http.StatusInternalServerError, "internal error while scanning the request"
			var re *reqError
			if errors.As(err, &re) {
				status, msg = re.status, re.msg
			}
			o.Log.Warn("request rejected", "req", id, "method", r.Method, "path", r.URL.Path,
				"outcome", "error", "status", status, "reason", msg, "scan_ms", time.Since(start).Milliseconds())
			if res != nil {
				writeAudit(&o, id, r, "error", len(raw), start, res.sess)
			} else {
				writeAudit(&o, id, r, "error", len(raw), start, nil)
			}
			writeError(w, status, "ailter_error", "ailter: "+msg, nil)
			return
		}
		if raw == nil { // empty body: forward unchanged
			r.Body = http.NoBody
			r.ContentLength = 0
			rp.ServeHTTP(w, r)
			return
		}
		o.Stats.request()
		sess := res.sess
		outcome := "forwarded"
		switch {
		case len(sess.Blocked) > 0 && !o.DryRun:
			outcome = "blocked"
		case o.DryRun:
			outcome = "dry_run"
		}
		logRequest(&o, id, r, outcome, len(raw), start, sess)
		writeAudit(&o, id, r, outcome, len(raw), start, sess)
		if outcome == "blocked" {
			o.Stats.block()
			writeError(w, http.StatusForbidden, "ailter_blocked",
				"ailter: request blocked: "+sess.FirstBlock(), sess.Blocked)
			return
		}
		body := res.out
		if o.DryRun {
			body = raw // forward the ORIGINAL body, no restorer
		} else {
			n := 0
			for _, c := range sess.Findings {
				n += c
			}
			o.Stats.redact(n)
			if o.Restore {
				if rs := sess.NewRestorer(); rs != nil {
					r = r.WithContext(context.WithValue(r.Context(), restorerKey{}, rs))
				}
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.TransferEncoding = nil
		r.Header.Del("Transfer-Encoding")
		r.Header.Set("Content-Length", strconv.Itoa(len(body)))
		rp.ServeHTTP(w, r)
	})
}

// scan reads and filters the request body. It returns the original body
// (nil when empty), and the scan result. Panics inside modules become errors.
func scan(w http.ResponseWriter, r *http.Request, o *Options) (raw []byte, res *scanResult, err error) {
	if enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))); enc != "" && enc != "identity" {
		return nil, nil, &reqError{http.StatusUnsupportedMediaType, "compressed request bodies are not supported"}
	}
	ct := r.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	if strings.HasPrefix(strings.ToLower(mt), "multipart/") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "multipart/") {
		return nil, nil, &reqError{http.StatusUnsupportedMediaType, "multipart request bodies are not supported"}
	}
	if r.ContentLength > o.MaxBody {
		return nil, nil, &reqError{http.StatusRequestEntityTooLarge, "request body is larger than the limit"}
	}
	raw, rerr := io.ReadAll(http.MaxBytesReader(w, r.Body, o.MaxBody))
	if rerr != nil {
		var mbe *http.MaxBytesError
		if errors.As(rerr, &mbe) {
			return nil, nil, &reqError{http.StatusRequestEntityTooLarge, "request body is larger than the limit"}
		}
		return nil, nil, &reqError{http.StatusBadRequest, "cannot read the request body"}
	}
	if len(raw) == 0 {
		return nil, nil, nil
	}
	if !utf8.Valid(raw) {
		return raw, nil, &reqError{http.StatusUnsupportedMediaType, "binary request bodies are not supported"}
	}
	defer func() {
		if rec := recover(); rec != nil {
			// The panic value may contain scanned text: log only its type.
			o.Log.Error("panic in scan", "type", fmt.Sprintf("%T", rec))
			err = errors.New("panic in scan")
		}
	}()
	sess := o.Engine.NewSession()
	sess.Deadline = time.Now().Add(o.ScanTimeout)
	sess.WantItems = o.Audit.Detail() || o.Log.Enabled(context.Background(), slog.LevelDebug)
	res = &scanResult{sess: sess}
	var out []byte
	if strings.Contains(strings.ToLower(ct), "json") && jsonValid(raw) {
		out = sess.RedactJSON(raw)
	} else {
		out = []byte(sess.RedactText(string(raw)))
	}
	if sess.Err() != nil {
		return raw, res, &reqError{http.StatusServiceUnavailable, "scan timeout, request not forwarded"}
	}
	res.out = out
	return raw, res, nil
}

func logRequest(o *Options, id string, r *http.Request, outcome string, size int, start time.Time, s *filter.Session) {
	if len(s.Findings) == 0 {
		return
	}
	attrs := []any{"req", id, "method", r.Method, "path", r.URL.Path, "outcome", outcome,
		"findings", s.Findings, "blocked", s.Blocked,
		"scan_ms", time.Since(start).Milliseconds(), "bytes", size}
	if o.DryRun && len(s.Blocked) > 0 {
		attrs = append(attrs, "would_block", s.Blocked)
	}
	o.Log.Info("request", attrs...)
	for _, it := range s.Items {
		o.Log.Debug("finding", "req", id, "entity", it.Entity, "path", it.Path, "len", it.Len)
	}
}

func writeAudit(o *Options, id string, r *http.Request, outcome string, size int, start time.Time, s *filter.Session) {
	if o.Audit == nil {
		return
	}
	rec := audit.Record{Req: id, Method: r.Method, Path: r.URL.Path, Mode: modeName(o),
		Outcome: outcome, Bytes: size, ScanMS: time.Since(start).Milliseconds()}
	if s != nil {
		if len(s.Findings) == 0 && outcome != "error" {
			return
		}
		rec.Findings = s.Findings
		rec.Blocked = s.Blocked
		for _, it := range s.Items {
			rec.Items = append(rec.Items, audit.Item{Entity: it.Entity, Path: it.Path, Len: it.Len, FP: it.FP})
		}
	}
	if err := o.Audit.Write(rec); err != nil {
		o.Log.Error("audit write failed", "err", err)
	}
}

func modeName(o *Options) string {
	if o.DryRun {
		return "dry_run"
	}
	return "enforce"
}

func newReqID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// writeError never echoes sensitive values, only entity names and paths.
func writeError(w http.ResponseWriter, status int, typ, msg string, entities []string) {
	kind := "error"
	if typ == "ailter_blocked" {
		kind = "blocked"
	}
	sort.Strings(entities)
	e := map[string]any{"type": typ, "message": msg}
	if len(entities) > 0 {
		e["entities"] = entities
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Ailter", kind)
	w.WriteHeader(status)
	b := marshalErr(e)
	_, _ = w.Write(b)
}

func restoreResponse(resp *http.Response, o *Options) error {
	rs, _ := resp.Request.Context().Value(restorerKey{}).(*filter.Restorer)
	if rs == nil {
		return nil
	}
	pass := func(why string) error {
		o.Log.Warn("response passed through unrestored", "reason", why, "status", resp.StatusCode)
		return nil
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		return pass("content-encoding " + enc)
	}
	ct := resp.Header.Get("Content-Type")
	switch {
	case strings.Contains(ct, "text/event-stream"):
		pr, pw := io.Pipe()
		src := resp.Body
		go func() {
			err := rs.Stream(src, pw)
			src.Close()
			pw.CloseWithError(err) // a stream error closes the client connection
		}()
		resp.Body = pr
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	case strings.Contains(ct, "json"):
		b, err := io.ReadAll(io.LimitReader(resp.Body, o.MaxBody+1))
		if err != nil || int64(len(b)) > o.MaxBody {
			// Never truncate: hand over what was read, then the rest (or the error).
			var rest io.Reader = resp.Body
			if err != nil {
				rest = errReader{err}
			}
			resp.Body = &multiReadCloser{io.MultiReader(bytes.NewReader(b), rest), resp.Body}
			if err != nil {
				return nil // the error reaches the client as an aborted connection
			}
			return pass("json body larger than max_body_mb")
		}
		resp.Body.Close()
		b = rs.RestoreJSON(b)
		resp.Body = io.NopCloser(bytes.NewReader(b))
		resp.ContentLength = int64(len(b))
		resp.Header.Set("Content-Length", strconv.Itoa(len(b)))
	default:
		return pass("unknown content type " + ct)
	}
	return nil
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

type multiReadCloser struct {
	io.Reader
	c io.Closer
}

func (m *multiReadCloser) Close() error { return m.c.Close() }
