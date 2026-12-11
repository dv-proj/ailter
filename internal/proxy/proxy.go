// Package proxy is a reverse proxy that filters request bodies before
// they leave the machine.
package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-filter/internal/filter"
)

const maxBody = 64 << 20

type restorerKey struct{}

// New builds the proxy. With restore, placeholders in responses are replaced
// back with the original values.
func New(upstream *url.URL, eng *filter.Engine, log *slog.Logger, restore bool) http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			r.Out.Host = upstream.Host
			r.Out.Header.Del("Accept-Encoding") // let Transport negotiate and decode gzip itself
		},
		ModifyResponse: restoreResponse,
		FlushInterval:  -1, // stream SSE immediately
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			if enc := r.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
				deny(w, http.StatusUnsupportedMediaType, "compressed request bodies are not supported", nil)
				return
			}
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
			if err != nil {
				deny(w, http.StatusRequestEntityTooLarge, "cannot read body: "+err.Error(), nil)
				return
			}
			if len(raw) > 0 {
				if !utf8.Valid(raw) {
					deny(w, http.StatusUnsupportedMediaType, "binary request bodies are not supported", nil)
					return
				}
				sess := eng.NewSession()
				var out []byte
				if strings.Contains(r.Header.Get("Content-Type"), "json") {
					out = sess.RedactJSON(raw)
				} else {
					out = []byte(sess.Redact(string(raw)))
				}
				if len(sess.Findings) > 0 {
					log.Info("filtered", "method", r.Method, "path", r.URL.Path, "findings", sess.Findings, "blocked", sess.Blocked)
				}
				if len(sess.Blocked) > 0 {
					deny(w, http.StatusForbidden, "request blocked: sensitive data detected", sess.Blocked)
					return
				}
				raw = out
				if restore {
					if rs := sess.NewRestorer(); rs != nil {
						r = r.WithContext(context.WithValue(r.Context(), restorerKey{}, rs))
					}
				}
			}
			r.Body = io.NopCloser(strings.NewReader(string(raw)))
			r.ContentLength = int64(len(raw))
			r.Header.Set("Content-Length", strconv.Itoa(len(raw)))
		}
		rp.ServeHTTP(w, r)
	})
}

// deny never echoes the sensitive values, only module names.
func deny(w http.ResponseWriter, code int, msg string, modules []string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"type": "ai-filter", "message": msg, "modules": modules}})
}

func restoreResponse(resp *http.Response) error {
	rs, _ := resp.Request.Context().Value(restorerKey{}).(*filter.Restorer)
	if rs == nil || resp.Header.Get("Content-Encoding") != "" {
		return nil
	}
	ct := resp.Header.Get("Content-Type")
	switch {
	case strings.Contains(ct, "text/event-stream"):
		pr, pw := io.Pipe()
		src := resp.Body
		go func() {
			err := rs.Stream(src, pw)
			src.Close()
			pw.CloseWithError(err)
		}()
		resp.Body = pr
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	case strings.Contains(ct, "json"):
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		resp.Body.Close()
		if err != nil {
			return err
		}
		b = rs.RestoreJSON(b)
		resp.Body = io.NopCloser(bytes.NewReader(b))
		resp.ContentLength = int64(len(b))
		resp.Header.Set("Content-Length", strconv.Itoa(len(b)))
	}
	return nil
}
