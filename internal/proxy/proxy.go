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
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/dv-proj/ailter/internal/audit"
	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/mode"
	"github.com/dv-proj/ailter/internal/replog"
	"github.com/dv-proj/ailter/internal/vocab"
	"github.com/dv-proj/ailter/internal/wire"
)

// HTTP header names and the media type of the bodies ailter writes itself.
const (
	headerContentType     = "Content-Type"
	headerContentLength   = "Content-Length"
	headerContentEncoding = "Content-Encoding"
	headerAcceptEncoding  = "Accept-Encoding"
	mimeJSON              = wire.MimeJSON
)

// ErrorKind is the "type" of the error body ailter answers with. The text is
// part of the response format (SPEC, section 8).
type ErrorKind string

// The error kinds.
const (
	ErrorKindError   ErrorKind = "ailter_error"   // the request could not be scanned
	ErrorKindBlocked ErrorKind = "ailter_blocked" // a block rule matched
)

// outcome is the audit outcome that goes with the error kind (also the X-Ailter header).
func (k ErrorKind) outcome() audit.Outcome {
	if k == ErrorKindBlocked {
		return audit.OutcomeBlocked
	}
	return audit.OutcomeError
}

// Options configure the proxy.
type Options struct {
	Upstream     *url.URL
	Engine       *filter.Engine
	Log          *slog.Logger
	Restore      bool
	DryRun       bool
	MaxBody      int64             // request body limit; also the limit for restoring a JSON response; required (the defaults live in config.Default)
	ScanTimeout  time.Duration     // time budget to scan one request; required
	Audit        *audit.Writer     // may be nil
	Replacements *replog.Writer    // original values of the replacements; may be nil
	Transport    http.RoundTripper // outbound transport; nil = http.DefaultTransport; Reload replaces it when not nil
	Stats        *Stats            // request counters; may be nil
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

// live is the part of Options that Reload replaces.
type live struct {
	engine      *filter.Engine
	restore     bool
	dryRun      bool
	maxBody     int64
	scanTimeout time.Duration
	transport   http.RoundTripper // nil = http.DefaultTransport
}

// Handler is the proxy. Reload swaps its engine-level settings atomically:
// a request uses the settings that were current when it arrived, nothing on
// the request path takes a lock.
type Handler struct {
	fixed Options // Upstream, Log, Audit, Replacements, Stats: never replaced
	cur   atomic.Pointer[live]
	rp    *httputil.ReverseProxy
}

// New builds the proxy handler.
func New(o Options) *Handler {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	h := &Handler{fixed: o}
	h.Reload(o) // also takes o.Transport
	h.rp = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(o.Upstream)
			r.Out.Host = o.Upstream.Host
			r.Out.Header.Del(headerAcceptEncoding) // let Transport negotiate and decode gzip itself
		},
		ModifyResponse: func(resp *http.Response) error {
			cur := h.options()
			return restoreResponse(resp, &cur)
		},
		FlushInterval: -1, // stream SSE immediately
		Transport:     roundTripFunc(h.roundTrip),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if !errors.Is(err, context.Canceled) { // the client went away: not an upstream failure
				o.Stats.fail()
			}
			o.Log.Warn("upstream error", vocab.LogMethod, r.Method, vocab.LogPath, r.URL.Path, vocab.LogErr, err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	return h
}

// roundTripFunc adapts the handler's current transport to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// roundTrip sends r through the transport that is current now, so a reload
// can switch the network settings without a new ReverseProxy.
func (h *Handler) roundTrip(r *http.Request) (*http.Response, error) {
	if t := h.cur.Load().transport; t != nil {
		return t.RoundTrip(r)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// Reload replaces Engine, Restore, DryRun, MaxBody and ScanTimeout with the
// values of o, and Transport when o has one (nil keeps the current one); the
// other fields of o are ignored. Requests in flight finish with the settings
// they started with. The caller closes the idle connections of a replaced
// transport.
func (h *Handler) Reload(o Options) {
	tr := o.Transport
	if tr == nil {
		if old := h.cur.Load(); old != nil {
			tr = old.transport
		}
	}
	h.cur.Store(&live{engine: o.Engine, restore: o.Restore, dryRun: o.DryRun, maxBody: o.MaxBody, scanTimeout: o.ScanTimeout, transport: tr})
}

// options returns the fixed options with the current engine-level settings.
func (h *Handler) options() Options {
	o, l := h.fixed, h.cur.Load()
	o.Engine, o.Restore, o.DryRun, o.MaxBody, o.ScanTimeout = l.engine, l.restore, l.dryRun, l.maxBody, l.scanTimeout
	return o
}

// Mode is the mode the proxy runs in now.
func (h *Handler) Mode() mode.Mode {
	if h.cur.Load().dryRun {
		return mode.DryRun
	}
	return mode.Enforce
}

// ServeHTTP answers the health check itself and filters everything else.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o := h.options()
	rp := h.rp
	if r.Method == http.MethodGet && r.URL.Path == wire.HealthPath {
		w.Header().Set(headerContentType, mimeJSON)
		_, _ = io.WriteString(w, wire.HealthBody)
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
		o.Log.Warn("request rejected", vocab.LogReq, id, vocab.LogMethod, r.Method, vocab.LogPath, r.URL.Path,
			vocab.LogOutcome, audit.OutcomeError, vocab.LogStatus, status, vocab.LogReason, msg, vocab.LogScanMS, time.Since(start).Milliseconds())
		var sess *filter.Session // nil when the scan failed before building one
		if res != nil {
			sess = res.sess
		}
		writeAudit(&o, id, r, audit.OutcomeError, len(raw), start, sess)
		writeError(w, status, ErrorKindError, vocab.ProductName+": "+msg, nil)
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
	outcome := audit.OutcomeForwarded
	switch {
	case len(sess.Blocked) > 0 && !o.DryRun:
		outcome = audit.OutcomeBlocked
	case o.DryRun:
		outcome = audit.OutcomeDryRun
	}
	logRequest(&o, id, r, outcome, len(raw), start, sess)
	writeAudit(&o, id, r, outcome, len(raw), start, sess)
	if outcome == audit.OutcomeBlocked {
		o.Stats.block()
		writeError(w, http.StatusForbidden, ErrorKindBlocked,
			vocab.ProductName+": request blocked: "+sess.FirstBlock(), sess.Blocked)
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
	r.Header.Set(headerContentLength, strconv.Itoa(len(body)))
	rp.ServeHTTP(w, r)
}

// scan reads and filters the request body. It returns the original body
// (nil when empty), and the scan result. Panics inside modules become errors.
func scan(w http.ResponseWriter, r *http.Request, o *Options) (raw []byte, res *scanResult, err error) {
	if enc := strings.ToLower(strings.TrimSpace(r.Header.Get(headerContentEncoding))); enc != "" && enc != "identity" {
		return nil, nil, &reqError{http.StatusUnsupportedMediaType, "compressed request bodies are not supported"}
	}
	ct := r.Header.Get(headerContentType)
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
			o.Log.Error("panic in scan", vocab.LogType, fmt.Sprintf("%T", rec))
			err = errors.New("panic in scan")
		}
	}()
	sess := o.Engine.NewSession()
	sess.Deadline = time.Now().Add(o.ScanTimeout)
	sess.WantItems = o.Audit.Detail() || o.Log.Enabled(context.Background(), slog.LevelDebug)
	if o.Replacements != nil {
		sess.OnReplace = func(entity, placeholder, value string) {
			if err := o.Replacements.Write(entity, placeholder, value); err != nil {
				o.Log.Error("replacements write failed", vocab.LogErr, err)
			}
		}
	}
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

func logRequest(o *Options, id string, r *http.Request, outcome audit.Outcome, size int, start time.Time, s *filter.Session) {
	if len(s.Findings) == 0 {
		return
	}
	attrs := []any{vocab.LogReq, id, vocab.LogMethod, r.Method, vocab.LogPath, r.URL.Path, vocab.LogOutcome, outcome,
		vocab.LogFindings, s.Findings, vocab.LogBlocked, s.Blocked,
		vocab.LogScanMS, time.Since(start).Milliseconds(), vocab.LogBytes, size}
	if o.DryRun && len(s.Blocked) > 0 {
		attrs = append(attrs, vocab.LogWouldBlock, s.Blocked)
	}
	o.Log.Info("request", attrs...)
	for _, it := range s.Items {
		o.Log.Debug("finding", vocab.LogReq, id, vocab.LogEntity, it.Entity, vocab.LogPath, it.Path, vocab.LogLen, it.Len)
	}
}

func writeAudit(o *Options, id string, r *http.Request, outcome audit.Outcome, size int, start time.Time, s *filter.Session) {
	if o.Audit == nil {
		return
	}
	rec := audit.Record{Req: id, Method: r.Method, Path: r.URL.Path, Mode: modeName(o),
		Outcome: outcome, Bytes: size, ScanMS: time.Since(start).Milliseconds()}
	if s != nil {
		if len(s.Findings) == 0 && outcome != audit.OutcomeError {
			return
		}
		rec.Findings = s.Findings
		rec.Blocked = s.Blocked
		for _, it := range s.Items {
			rec.Items = append(rec.Items, audit.Item{Entity: it.Entity, PH: it.Placeholder, Path: it.Path, Len: it.Len, FP: it.FP})
		}
	}
	if err := o.Audit.Write(rec); err != nil {
		o.Log.Error("audit write failed", vocab.LogErr, err)
	}
}

func modeName(o *Options) mode.Mode {
	if o.DryRun {
		return mode.DryRun
	}
	return mode.Enforce
}

func newReqID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// writeError never echoes sensitive values, only entity names and paths.
func writeError(w http.ResponseWriter, status int, typ ErrorKind, msg string, entities []string) {
	sort.Strings(entities)
	e := map[string]any{jsonKeyType: typ, "message": msg}
	if len(entities) > 0 {
		e["entities"] = entities
	}
	w.Header().Set(headerContentType, mimeJSON)
	w.Header().Set("X-Ailter", typ.outcome().String())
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
		o.Log.Warn("response passed through unrestored", vocab.LogReason, why, vocab.LogStatus, resp.StatusCode)
		return nil
	}
	if enc := resp.Header.Get(headerContentEncoding); enc != "" && enc != "identity" {
		return pass("content-encoding " + enc)
	}
	ct := resp.Header.Get(headerContentType)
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
		resp.Header.Del(headerContentLength)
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
				//nolint:nilerr // the read error is not returned: it reaches the client as an aborted connection through errReader
				return nil
			}
			return pass("json body larger than max_body_mb")
		}
		resp.Body.Close()
		b = rs.RestoreJSON(b)
		resp.Body = io.NopCloser(bytes.NewReader(b))
		resp.ContentLength = int64(len(b))
		resp.Header.Set(headerContentLength, strconv.Itoa(len(b)))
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
