package netx_test

import (
	"bufio"
	"context"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dv-proj/ailter/internal/netx"
)

func get(t *testing.T, tr *http.Transport, u string) (*http.Response, error) {
	t.Helper()
	c := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	return c.Get(u)
}

func body(t *testing.T, r *http.Response) string {
	t.Helper()
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeCA(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ca.pem")
	pemb := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(p, pemb, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseProxy(t *testing.T) {
	for _, s := range []netx.ProxySetting{netx.ProxyEnv, netx.ProxyNone, "http://127.0.0.1:3128", "https://p.example:443", "socks5://u:p@h:1080", "socks5h://127.0.0.1:1080"} {
		if _, err := netx.ParseProxy(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	for _, s := range []netx.ProxySetting{"", "ftp://h:21", "h:3128", "http://", "http:///x", "socks4://h:1", "http://h:99999", "http://u:secretpw@h:%zz"} {
		_, err := netx.ParseProxy(s)
		if err == nil {
			t.Errorf("%q accepted", s)
		} else if strings.Contains(err.Error(), "secretpw") {
			t.Errorf("error leaks credentials: %v", err)
		}
	}
}

func TestRedactProxy(t *testing.T) {
	cases := map[string]string{
		string(netx.ProxyEnv):        "env",
		"http://h:3128":              "http://h:3128",
		"http://user:pw@h:3128":      "http://***@h:3128",
		"socks5h://user@127.0.0.1:1": "socks5h://***@127.0.0.1:1",
	}
	for in, want := range cases {
		if got := netx.RedactProxy(in); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestNewErrors(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(bad, []byte("not pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		o    netx.Options
		want string
	}{
		{netx.Options{Proxy: "ftp://x:1"}, "proxy"},
		{netx.Options{Bind: "0.0.0.0"}, "bind"},
		{netx.Options{Bind: "a/b"}, "bind"},
		{netx.Options{CAFile: filepath.Join(t.TempDir(), "missing.pem")}, "ca_file"},
		{netx.Options{CAFile: bad}, "ca_file"},
	} {
		if _, err := netx.New(c.o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: err = %v, want mention of %s", c.o, err, c.want)
		}
	}
}

func TestProxyModes(t *testing.T) {
	tr, err := netx.New(netx.Options{})
	if err != nil || tr.Proxy == nil || !tr.ForceAttemptHTTP2 {
		t.Fatalf("default: %v %v", tr, err)
	}
	tr, err = netx.New(netx.Options{Proxy: netx.ProxyNone})
	if err != nil || tr.Proxy != nil {
		t.Fatalf("none: %v", err)
	}
}

// A plain-http request goes to the proxy as an absolute URI.
func TestHTTPProxyPlain(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "direct") }))
	defer up.Close()
	var mu sync.Mutex
	var seen, auth string
	px := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen, auth = r.URL.String(), r.Header.Get("Proxy-Authorization")
		mu.Unlock()
		io.WriteString(w, "via proxy")
	}))
	defer px.Close()
	pu, _ := url.Parse(px.URL)
	tr, err := netx.New(netx.Options{Proxy: netx.ProxySetting("http://bob:pw@" + pu.Host)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := get(t, tr, "http://upstream.invalid/v1/x")
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, r); got != "via proxy" {
		t.Errorf("body = %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if seen != "http://upstream.invalid/v1/x" || !strings.HasPrefix(auth, "Basic ") {
		t.Errorf("proxy saw %q auth %q", seen, auth)
	}
	// "none" ignores the proxy and goes direct.
	tr, _ = netx.New(netx.Options{Proxy: netx.ProxyNone})
	r, err = get(t, tr, up.URL)
	if err != nil || body(t, r) != "direct" {
		t.Errorf("none: %v", err)
	}
}

// connectProxy is a minimal HTTP CONNECT proxy.
func connectProxy(t *testing.T, wantAuth bool, hits *sync.Map) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "connect only", http.StatusMethodNotAllowed)
			return
		}
		if wantAuth && r.Header.Get("Proxy-Authorization") == "" {
			http.Error(w, "auth", http.StatusProxyAuthRequired)
			return
		}
		dst, err := net.Dial(netTCP, r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		hits.Store(r.Host, true)
		w.WriteHeader(http.StatusOK)
		cl, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			_ = dst.Close()
			return
		}
		go func() { _, _ = io.Copy(dst, cl); _ = dst.Close() }()
		go func() { _, _ = io.Copy(cl, dst); _ = cl.Close() }()
	}))
}

func TestHTTPProxyConnectWithCA(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "tls ok") }))
	defer up.Close()
	var hits sync.Map
	px := connectProxy(t, true, &hits)
	defer px.Close()
	pu, _ := url.Parse(px.URL)
	u, _ := url.Parse(up.URL)

	// Without the CA the server certificate is rejected.
	tr, err := netx.New(netx.Options{Proxy: netx.ProxySetting("http://bob:pw@" + pu.Host)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := get(t, tr, up.URL); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
	tr, err = netx.New(netx.Options{Proxy: netx.ProxySetting("http://bob:pw@" + pu.Host), CAFile: writeCA(t, up)})
	if err != nil {
		t.Fatal(err)
	}
	r, err := get(t, tr, up.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, r); got != "tls ok" {
		t.Errorf("body = %q", got)
	}
	if _, ok := hits.Load(u.Host); !ok {
		t.Error("request did not go through the proxy")
	}
}

// socksServer is a tiny SOCKS5 server (no auth). It maps the requested
// domain name to a real address, which proves that the proxy resolves names.
func socksServer(t *testing.T, resolve map[string]string, domains chan<- string) string {
	t.Helper()
	l, err := net.Listen(netTCP, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				br := bufio.NewReader(c)
				h := make([]byte, 2)
				if _, err := io.ReadFull(br, h); err != nil || h[0] != 5 {
					return
				}
				if _, err := io.CopyN(io.Discard, br, int64(h[1])); err != nil {
					return
				}
				_, _ = c.Write([]byte{5, 0})
				req := make([]byte, 4)
				if _, err := io.ReadFull(br, req); err != nil || req[1] != 1 {
					return
				}
				var host string
				switch req[3] {
				case 3:
					n, _ := br.ReadByte()
					d := make([]byte, n)
					_, _ = io.ReadFull(br, d)
					host = string(d)
					domains <- host
				case 1:
					ip := make([]byte, 4)
					_, _ = io.ReadFull(br, ip)
					host = net.IP(ip).String()
				default:
					return
				}
				pb := make([]byte, 2)
				_, _ = io.ReadFull(br, pb)
				port := int(pb[0])<<8 | int(pb[1])
				addr := net.JoinHostPort(host, strconv.Itoa(port))
				if a, ok := resolve[host]; ok {
					addr = a
				}
				dst, err := net.Dial(netTCP, addr)
				if err != nil {
					_, _ = c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
					return
				}
				defer func() { _ = dst.Close() }()
				_, _ = c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				go func() { _, _ = io.Copy(dst, br) }()
				_, _ = io.Copy(c, dst)
			}()
		}
	}()
	return l.Addr().String()
}

func TestSocks5h(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "via socks") }))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	domains := make(chan string, 4)
	addr := socksServer(t, map[string]string{"only-the-proxy-knows.invalid": u.Host}, domains)
	for _, scheme := range []string{"socks5h", "socks5"} {
		tr, err := netx.New(netx.Options{Proxy: netx.ProxySetting(scheme + "://user:pw@" + addr)})
		if err != nil {
			t.Fatal(err)
		}
		r, err := get(t, tr, "http://only-the-proxy-knows.invalid:"+u.Port()+"/")
		if err != nil {
			t.Fatalf("%s: %v", scheme, err)
		}
		if got := body(t, r); got != "via socks" {
			t.Errorf("%s: body = %q", scheme, got)
		}
		select {
		case d := <-domains:
			if d != "only-the-proxy-knows.invalid" {
				t.Errorf("%s: proxy got %q", scheme, d)
			}
		default:
			t.Errorf("%s: proxy did not receive the domain name", scheme)
		}
	}
}

func TestBindSourceIP(t *testing.T) {
	if runtime.GOOS != osLinux {
		t.Skip("127.0.0.0/8 is bound to loopback as a whole only on Linux")
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		io.WriteString(w, host)
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)

	tr, err := netx.New(netx.Options{Proxy: netx.ProxyNone, Bind: "127.0.0.2"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := get(t, tr, up.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, r); got != "127.0.0.2" {
		t.Errorf("source = %s", got)
	}
	// Bound dial to a hostname (resolved by the system resolver).
	tr, _ = netx.New(netx.Options{Proxy: netx.ProxyNone, Bind: "127.0.0.3"})
	r, err = get(t, tr, "http://localhost:"+u.Port())
	if err != nil {
		t.Fatal(err)
	}
	if got := body(t, r); got != "127.0.0.3" {
		t.Errorf("source via localhost = %s", got)
	}
	// The dial to the proxy is bound too.
	l, err := net.Listen(netTCP, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	seen := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		seen <- host
		_ = c.Close()
	}()
	tr, _ = netx.New(netx.Options{Proxy: netx.ProxySetting("http://" + l.Addr().String()), Bind: "127.0.0.4"})
	_, _ = get(t, tr, "http://upstream.invalid/")
	select {
	case h := <-seen:
		if h != "127.0.0.4" {
			t.Errorf("proxy saw source %s", h)
		}
	case <-time.After(3 * time.Second):
		t.Error("proxy was not contacted")
	}
}

func TestBindInterfaceLoopback(t *testing.T) {
	if runtime.GOOS != osLinux {
		t.Skip("interface name of loopback differs")
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	defer up.Close()
	tr, err := netx.New(netx.Options{Proxy: netx.ProxyNone, Bind: "lo"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := get(t, tr, up.URL)
	if err != nil || body(t, r) != "ok" {
		t.Fatalf("lo: %v", err)
	}
}

// The kill switch: a missing interface fails the dial, never falls back.
func TestBindMissingInterface(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("request reached the upstream") }))
	defer up.Close()
	tr, err := netx.New(netx.Options{Proxy: netx.ProxyNone, Bind: missingIface})
	if err != nil {
		t.Fatalf("a missing interface must not fail the start: %v", err)
	}
	_, err = get(t, tr, up.URL)
	if err == nil || !strings.Contains(err.Error(), missingIface) {
		t.Fatalf("err = %v", err)
	}
	if netx.BindStatus(missingIface) == nil {
		t.Error("BindStatus should report the missing interface")
	}
	if err := netx.BindStatus("127.0.0.1"); err != nil {
		t.Error(err)
	}
}

// The interface is looked up on every dial: a reconnect with a new address works.
func TestBindInterfaceReresolved(t *testing.T) {
	if runtime.GOOS != osLinux {
		t.Skip("needs 127.0.0.0/8")
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		io.WriteString(w, host)
	}))
	defer up.Close()
	var mu sync.Mutex
	state := []netip.Addr{netip.MustParseAddr("127.0.0.5")}
	var calls int
	tr, err := netx.NewTransport(netx.Options{Proxy: netx.ProxyNone, Bind: "wg-test"}, func(string) ([]netip.Addr, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if state == nil {
			return nil, io.ErrClosedPipe
		}
		return state, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"127.0.0.5", "127.0.0.6"} {
		tr.CloseIdleConnections()
		r, err := get(t, tr, up.URL)
		if err != nil {
			t.Fatal(err)
		}
		if got := body(t, r); got != want {
			t.Errorf("source = %s, want %s", got, want)
		}
		mu.Lock()
		state = []netip.Addr{netip.MustParseAddr("127.0.0.6")}
		mu.Unlock()
	}
	mu.Lock()
	state = nil
	mu.Unlock()
	tr.CloseIdleConnections()
	if _, err := get(t, tr, up.URL); err == nil {
		t.Error("dial succeeded without an interface address")
	}
	if calls < 3 {
		t.Errorf("lookup calls = %d", calls)
	}
}

func TestPickSource(t *testing.T) {
	v4, v6 := netip.MustParseAddr("10.0.0.2"), netip.MustParseAddr("fd00::2")
	if s, ok := netx.PickSource([]netip.Addr{v4, v6}, []netip.Addr{netip.MustParseAddr("2001:db8::1")}); !ok || s != v6 {
		t.Errorf("v6 target: %v %v", s, ok)
	}
	if s, ok := netx.PickSource([]netip.Addr{v4, v6}, []netip.Addr{netip.MustParseAddr("1.2.3.4")}); !ok || s != v4 {
		t.Errorf("v4 target: %v %v", s, ok)
	}
	if _, ok := netx.PickSource([]netip.Addr{v4}, []netip.Addr{netip.MustParseAddr("2001:db8::1")}); ok {
		t.Error("family mismatch accepted")
	}
}

func TestDialTimeout(t *testing.T) {
	tr, err := netx.New(netx.Options{Proxy: netx.ProxyNone, DialTimeout: 150 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// 192.0.2.0/24 is reserved for documentation: the dial must not hang.
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://192.0.2.1:81/", nil)
	start := time.Now()
	if r, err := tr.RoundTrip(req); err == nil {
		r.Body.Close()
	}
	if time.Since(start) > 2500*time.Millisecond {
		t.Error("dial timeout not applied")
	}
}

func TestSchemeValidProxy(t *testing.T) {
	for s, want := range map[netx.Scheme]bool{
		netx.SchemeHTTP: true, netx.SchemeHTTPS: true, netx.SchemeSOCKS5: true, netx.SchemeSOCKS5H: true,
		"": false, "ftp": false, "socks4": false, "HTTP": false,
	} {
		if got := s.ValidProxy(); got != want {
			t.Errorf("Scheme(%q).ValidProxy() = %v, want %v", string(s), got, want)
		}
	}
	u, _ := url.Parse("socks5h://h:1")
	if netx.SchemeOf(u) != netx.SchemeSOCKS5H {
		t.Errorf("SchemeOf = %q", netx.SchemeOf(u))
	}
}
