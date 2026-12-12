// Package netx builds the outbound HTTP transport: an optional proxy, an
// optional source address or interface to bind to, and extra CA certificates.
package netx

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

// ProxySetting is the proxy setting: ProxyEnv, ProxyNone or a proxy URL.
type ProxySetting string

// Proxy modes (the non-URL values of the proxy setting).
const (
	ProxyEnv  ProxySetting = "env"
	ProxyNone ProxySetting = "none"
)

// Scheme is a URL scheme.
type Scheme string

// The URL schemes ailter handles: http and https for upstreams, all four for proxies.
const (
	SchemeHTTP    Scheme = "http"
	SchemeHTTPS   Scheme = "https"
	SchemeSOCKS5  Scheme = "socks5"
	SchemeSOCKS5H Scheme = "socks5h"
)

// SchemeOf returns the scheme of u.
func SchemeOf(u *url.URL) Scheme { return Scheme(u.Scheme) }

// ValidProxy reports whether a proxy URL may use the scheme.
func (s Scheme) ValidProxy() bool {
	switch s {
	case SchemeHTTP, SchemeHTTPS, SchemeSOCKS5, SchemeSOCKS5H:
		return true
	}
	return false
}

// DefaultDialTimeout is used when Options.DialTimeout is zero.
const DefaultDialTimeout = 10 * time.Second

// Options configure the transport.
type Options struct {
	Proxy       ProxySetting  // "env" (or empty), "none", or a proxy URL
	Bind        string        // interface name or local IP; empty = no binding
	CAFile      string        // extra PEM CA bundle; empty = system pool only
	DialTimeout time.Duration // zero = DefaultDialTimeout
}

// ParseProxy validates a proxy setting. It returns the proxy URL, or nil for
// the "env" and "none" modes. Errors never contain the credentials.
func ParseProxy(s ProxySetting) (*url.URL, error) {
	if s == ProxyEnv || s == ProxyNone {
		return nil, nil
	}
	if s == "" {
		return nil, errors.New(`must be "env", "none" or a proxy URL`)
	}
	u, err := url.Parse(string(s))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the *url.Error text would repeat the whole URL
		}
		return nil, fmt.Errorf("not a valid URL: %v", err)
	}
	if !SchemeOf(u).ValidProxy() {
		return nil, fmt.Errorf(`scheme %q is not supported (use "env", "none", or http, https, socks5, socks5h)`, u.Scheme)
	}
	if u.Hostname() == "" {
		return nil, errors.New("proxy URL has no host")
	}
	if p := u.Port(); p != "" {
		if n, err := net.LookupPort("tcp", p); err != nil || n == 0 {
			return nil, fmt.Errorf("bad port %q", p)
		}
	}
	return u, nil
}

// RedactProxy replaces credentials in a proxy URL with ***.
func RedactProxy(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	u.User = nil
	return strings.Replace(u.String(), "://", "://***@", 1)
}

// bindSpec is a parsed bind setting: a fixed address or an interface name.
type bindSpec struct {
	ip    netip.Addr
	iface string
}

func parseBind(s string) (bindSpec, error) {
	if s == "" {
		return bindSpec{}, nil
	}
	if strings.TrimSpace(s) != s {
		return bindSpec{}, errors.New("must not start or end with spaces")
	}
	if a, err := netip.ParseAddr(s); err == nil {
		if a.IsUnspecified() || a.IsMulticast() || a.Zone() != "" {
			return bindSpec{}, fmt.Errorf("%s is not a usable source address", s)
		}
		return bindSpec{ip: a}, nil
	}
	if strings.ContainsAny(s, "/,;") {
		return bindSpec{}, fmt.Errorf("%q is neither an IP address nor an interface name", s)
	}
	return bindSpec{iface: s}, nil
}

// ValidateBind checks the syntax of a bind setting. It does not look at the
// interfaces: the VPN may come up after the start.
func ValidateBind(s string) error {
	_, err := parseBind(s)
	return err
}

// BindStatus reports whether the bind setting resolves to a usable address right now.
func BindStatus(s string) error {
	b, err := parseBind(s)
	if err != nil || b == (bindSpec{}) {
		return err
	}
	_, err = b.addrs(ifaceAddrs)
	return err
}

// LoadCA reads and parses a PEM CA bundle.
func LoadCA(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if !x509.NewCertPool().AppendCertsFromPEM(b) {
		return nil, fmt.Errorf("%s: no valid PEM certificates found", path)
	}
	return b, nil
}

// addrs returns the usable source addresses.
func (b bindSpec) addrs(lookup func(string) ([]netip.Addr, error)) ([]netip.Addr, error) {
	if b.ip.IsValid() {
		return []netip.Addr{b.ip}, nil
	}
	all, err := lookup(b.iface)
	if err != nil {
		return nil, fmt.Errorf("bind %q: %v", b.iface, err)
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("bind %q: interface has no usable address", b.iface)
	}
	return all, nil
}

// ifaceAddrs lists the addresses of a named interface that can be a source
// address. Link-local and multicast addresses are skipped; loopback
// addresses only count for a loopback interface.
func ifaceAddrs(name string) ([]netip.Addr, error) {
	ifc, err := net.InterfaceByName(name)
	if err != nil {
		return nil, errors.New("no such interface")
	}
	if ifc.Flags&net.FlagUp == 0 {
		return nil, errors.New("interface is down")
	}
	as, err := ifc.Addrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, a := range as {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		addr, ok := netip.AddrFromSlice(ip)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		if addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() {
			continue
		}
		if addr.IsLoopback() && ifc.Flags&net.FlagLoopback == 0 {
			continue
		}
		out = append(out, addr)
	}
	return out, nil
}

// pickSource chooses the source address for a target: the family of the
// first target address wins, any other family is the fallback.
func pickSource(src []netip.Addr, target []netip.Addr) (netip.Addr, bool) {
	for _, t := range target {
		for _, s := range src {
			if s.Is4() == t.Is4() {
				return s, true
			}
		}
	}
	return netip.Addr{}, false
}

type dialer struct {
	d      net.Dialer
	bind   bindSpec
	lookup func(string) ([]netip.Addr, error)
}

// dialContext dials from the bound source address. It resolves an interface
// name on every call and never falls back to an unbound dial.
func (d *dialer) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	src, err := d.bind.addrs(d.lookup)
	if err != nil {
		return nil, err
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var target []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		target = []netip.Addr{ip.Unmap()}
	} else {
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			target = append(target, ip.Unmap())
		}
	}
	s, ok := pickSource(src, target)
	if !ok {
		return nil, fmt.Errorf("bind %s: no source address of the same family as %s", d.bind.String(), host)
	}
	nd := d.d
	nd.LocalAddr = &net.TCPAddr{IP: net.IP(s.AsSlice())}
	return nd.DialContext(ctx, network, addr)
}

func (b bindSpec) String() string {
	if b.ip.IsValid() {
		return b.ip.String()
	}
	return b.iface
}

// New builds the transport. It does not touch the network.
func New(o Options) (*http.Transport, error) {
	return newTransport(o, ifaceAddrs)
}

func newTransport(o Options, lookup func(string) ([]netip.Addr, error)) (*http.Transport, error) {
	if o.Proxy == "" {
		o.Proxy = ProxyEnv
	}
	if o.DialTimeout <= 0 {
		o.DialTimeout = DefaultDialTimeout
	}
	pu, err := ParseProxy(o.Proxy)
	if err != nil {
		return nil, fmt.Errorf("proxy: %v", err)
	}
	b, err := parseBind(o.Bind)
	if err != nil {
		return nil, fmt.Errorf("bind: %v", err)
	}
	d := &net.Dialer{Timeout: o.DialTimeout, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext:           d.DialContext,
	}
	switch o.Proxy {
	case ProxyEnv:
		t.Proxy = http.ProxyFromEnvironment
	case ProxyNone:
	default:
		t.Proxy = http.ProxyURL(pu)
	}
	if b != (bindSpec{}) {
		t.DialContext = (&dialer{d: *d, bind: b, lookup: lookup}).dialContext
	}
	if o.CAFile != "" {
		pem, err := LoadCA(o.CAFile)
		if err != nil {
			return nil, fmt.Errorf("ca_file: %v", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		pool.AppendCertsFromPEM(pem)
		t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return t, nil
}
