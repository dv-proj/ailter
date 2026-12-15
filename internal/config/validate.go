package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/netx"
)

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(strings.Trim(h, "[]"))
	return err == nil && a.IsLoopback()
}

func (c *Config) validate() error {
	c.warnings = nil
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("config: listen: %q: %v", c.Listen, err)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("config: listen: bad port %q", port)
	}
	if !isLoopbackHost(host) && !c.AllowRemote {
		return fmt.Errorf("config: listen: %q is not a loopback address; set allow_remote to accept it (an open proxy would let others use the client's API key)", c.Listen)
	}
	if c.AllowRemote {
		c.warnings = append(c.warnings, "allow_remote is on: anyone who can reach the listen address can use the client's API key")
	}
	if err := c.validateStatusListen(); err != nil {
		return err
	}
	up, err := url.Parse(c.Upstream)
	if err != nil || up.Host == "" || (netx.SchemeOf(up) != netx.SchemeHTTP && netx.SchemeOf(up) != netx.SchemeHTTPS) {
		return fmt.Errorf("config: upstream: %q needs an http(s) scheme and a host", c.Upstream)
	}
	if netx.SchemeOf(up) == netx.SchemeHTTP && !isLoopbackHost(up.Hostname()) {
		c.warnings = append(c.warnings, "upstream uses plain http to a non-loopback host")
	}
	if !c.Mode.Valid() {
		return fmt.Errorf("config: mode: %q must be enforce or dry_run", c.Mode)
	}
	if err := filter.ValidatePlaceholder(c.Placeholder); err != nil {
		return fmt.Errorf("config: placeholder: %v", err)
	}
	if c.MaxBodyMB < 1 || c.MaxBodyMB > 1024 {
		return fmt.Errorf("config: max_body_mb: %d must be in 1..1024", c.MaxBodyMB)
	}
	if c.ScanTimeoutMS < 100 {
		return fmt.Errorf("config: scan_timeout_ms: %d must be >= 100", c.ScanTimeoutMS)
	}
	if c.CacheMB < 0 {
		return fmt.Errorf("config: cache_mb: %d must be >= 0", c.CacheMB)
	}
	if c.JSON.SkipBase64Min < 0 {
		return fmt.Errorf("config: json.skip_base64_min: %d must be >= 0", c.JSON.SkipBase64Min)
	}
	if c.JSON.EmbeddedDepth < 0 || c.JSON.EmbeddedDepth > 5 {
		return fmt.Errorf("config: json.embedded_depth: %d must be in 0..5", c.JSON.EmbeddedDepth)
	}
	if !c.Log.Level.Valid() {
		return fmt.Errorf("config: log.level: %q must be debug, info, warn or error", c.Log.Level)
	}
	if !c.Log.Format.Valid() {
		return fmt.Errorf("config: log.format: %q must be text or json", c.Log.Format)
	}
	if c.Log.MaxMB < 1 {
		return fmt.Errorf("config: log.max_mb: %d must be >= 1", c.Log.MaxMB)
	}
	if c.Log.Keep < 1 || c.Log.Keep > 20 {
		return fmt.Errorf("config: log.keep: %d must be in 1..20", c.Log.Keep)
	}
	if c.Audit.MaxMB < 1 {
		return fmt.Errorf("config: audit.max_mb: %d must be >= 1", c.Audit.MaxMB)
	}
	if err := c.validateAuditPath(); err != nil {
		return err
	}
	if c.Audit.Replacements && c.Audit.Path == "" {
		return fmt.Errorf("config: %s needs %s: the replacements file is written into the audit directory", KeyAuditReplacements, keyAuditPath)
	}
	if err := c.validateNetwork(); err != nil {
		return err
	}
	return c.build()
}

// oldAuditExts are the extensions of an audit.path that still names a file, as
// it did before the setting became a directory.
var oldAuditExts = []string{".jsonl", ".json", ".log"}

// validateAuditPath rejects an audit.path that names a file: the setting is a
// directory, and the files audit.jsonl and audit.replacements.jsonl are added.
func (c *Config) validateAuditPath() error {
	p := c.Audit.Path
	if p == "" {
		return nil
	}
	st, err := os.Stat(p)
	isDir := err == nil && st.IsDir()
	isFile := err == nil && !isDir
	named := slices.Contains(oldAuditExts, strings.ToLower(filepath.Ext(p)))
	if isFile || (named && !isDir) { // a directory that happens to have such a name is fine
		return fmt.Errorf("config: %s: %q is a file; the setting is a directory now and the file %s is created inside it: give the directory", keyAuditPath, p, AuditFileName)
	}
	return nil
}

// validateStatusListen checks status_listen: "off" or a loopback host:port
// with a port in 1..65535 that differs from this config's listen address.
func (c *Config) validateStatusListen() error {
	if c.StatusListen == StatusOff {
		return nil
	}
	host, port, err := net.SplitHostPort(c.StatusListen)
	if err != nil {
		return fmt.Errorf("config: status_listen: %q: %v (use host:port or %q)", c.StatusListen, err, StatusOff)
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("config: status_listen: bad port %q (must be 1..65535)", port)
	}
	if !isLoopbackHost(host) {
		return fmt.Errorf("config: status_listen: %q is not a loopback address (127.0.0.1, ::1 or localhost): the status page shows upstream hosts and counters", c.StatusListen)
	}
	if listenOverlap(c.StatusListen, c.Listen) {
		return fmt.Errorf("config: status_listen: %q is the same address as listen", c.StatusListen)
	}
	return nil
}

func (c *Config) validateNetwork() error {
	n := c.Network
	pu, err := netx.ParseProxy(n.Proxy)
	if err != nil {
		return fmt.Errorf("config: network.proxy: %v", err)
	}
	if pu != nil && netx.SchemeOf(pu) == netx.SchemeHTTP && pu.User != nil && !isLoopbackHost(pu.Hostname()) {
		c.warnings = append(c.warnings, "network.proxy: credentials are sent in clear text over http to a non-loopback proxy")
	}
	if err := netx.ValidateBind(n.Bind); err != nil {
		return fmt.Errorf("config: network.bind: %v", err)
	}
	if n.CAFile != "" {
		if _, err := netx.LoadCA(n.CAFile); err != nil {
			return fmt.Errorf("config: network.ca_file: %v", err)
		}
	}
	if n.DialTimeoutMS < 100 {
		return fmt.Errorf("config: network.dial_timeout_ms: %d must be >= 100", n.DialTimeoutMS)
	}
	return nil
}
