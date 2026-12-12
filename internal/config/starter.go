package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Provider is one entry of starter_providers.json. Only Name and Upstream go
// into the generated config; Clients and Paths are notes for the docs (the
// usual API path of each protocol, which the client adds itself).
type Provider struct {
	Name     string            `json:"name"`
	Upstream string            `json:"upstream"`
	Clients  string            `json:"clients"`
	Paths    map[string]string `json:"paths"`
}

//go:embed starter_providers.json
var starterProviders []byte

// StarterProviders are the named configs written into a new per-user config,
// read from starter_providers.json (edit that file to change the list).
// OpenCode and the other clients that take any provider use the entry of the
// provider they are set to.
var StarterProviders = mustParseProviders(starterProviders)

// parseProviders reads the {"providers": [...]} document; "_comment" is
// allowed, other unknown fields are errors.
func parseProviders(data []byte) ([]Provider, error) {
	var doc struct {
		Comment   string     `json:"_comment"`
		Providers []Provider `json:"providers"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("starter_providers.json: %v", err)
	}
	if len(doc.Providers) == 0 {
		return nil, errors.New("starter_providers.json: no providers")
	}
	seen := map[string]bool{}
	for i, p := range doc.Providers {
		if !nameRe.MatchString(p.Name) || p.Name == DefaultsKey || seen[p.Name] {
			return nil, fmt.Errorf("starter_providers.json: provider %d: bad or duplicate name %q", i+1, p.Name)
		}
		seen[p.Name] = true
		u, err := url.Parse(p.Upstream)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || (u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("starter_providers.json: %s: upstream %q must be an http(s) host without a path", p.Name, p.Upstream)
		}
		for k, v := range p.Paths {
			if k == "" || !strings.HasPrefix(v, "/") {
				return nil, fmt.Errorf("starter_providers.json: %s: path %q=%q must start with /", p.Name, k, v)
			}
		}
	}
	return doc.Providers, nil
}

func mustParseProviders(data []byte) []Provider {
	p, err := parseProviders(data)
	if err != nil {
		panic(err) // the embedded file is checked by tests
	}
	return p
}

// FirstStarterPort is the listen port of the first starter entry; the next
// entries take the following ports, skipping the status port.
const FirstStarterPort = 8787

// StarterPorts returns the listen port of every StarterProviders entry (same
// order): FirstStarterPort upwards, without statusPort.
func StarterPorts(statusPort int) []int {
	ports := make([]int, 0, len(StarterProviders))
	for p := FirstStarterPort; len(ports) < len(StarterProviders); p++ {
		if p != statusPort {
			ports = append(ports, p)
		}
	}
	return ports
}

// StarterJSON is the content of a new config: shared settings in "_default"
// (log path when logPath is set, the status port when statusPort > 0) and one
// named config per StarterProviders entry.
func StarterJSON(logPath string, statusPort int) []byte {
	shared := map[string]any{}
	if logPath != "" {
		shared["log"] = map[string]any{"path": logPath}
	}
	if statusPort > 0 {
		shared["status_listen"] = fmt.Sprintf("127.0.0.1:%d", statusPort)
	}
	doc := map[string]any{}
	if len(shared) > 0 {
		doc["_default"] = shared
	}
	for i, p := range StarterPorts(statusPort) {
		a := StarterProviders[i]
		doc[a.Name] = map[string]any{"listen": fmt.Sprintf("127.0.0.1:%d", p), "upstream": a.Upstream}
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return append(b, '\n')
}
