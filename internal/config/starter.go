package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dv-proj/ailter/internal/modules"
	"github.com/dv-proj/ailter/internal/netx"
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
		if err != nil || u.Host == "" || (netx.SchemeOf(u) != netx.SchemeHTTP && netx.SchemeOf(u) != netx.SchemeHTTPS) || (u.Path != "" && u.Path != "/") {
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

// StarterJSON is the content of a new config file (JSON with comments): the
// settings shared by every config in "_default" (the status port when
// statusPort > 0, mode, and commented-out examples of log, allow, exclude,
// custom, audit and other fields, and a live "modules" object with the email
// and token entities on and one commented line per other entity) and one named config per
// StarterProviders entry. To switch an example on, remove the "// " in front
// of its lines; the "modules" braces are already on.
func StarterJSON(logPath string, statusPort int) []byte {
	q := func(v string) string { b, _ := json.Marshal(v); return string(b) }
	var b strings.Builder
	b.WriteString(starterHeader)
	b.WriteString("  \"_default\": {\n")
	// Absolute paths: a bare file name would land in the working directory of the process.
	dir := DefaultLogDir(os.Getenv)
	if logPath != "" {
		dir = filepath.Dir(logPath)
	}
	inDir := func(name string) string {
		if dir == "" {
			return name
		}
		return filepath.Join(dir, name)
	}
	if logPath == "" {
		logPath = inDir(starterLogFile)
	}
	fmt.Fprintf(&b, "    // Log file (stderr when not set).\n    // \"log\": {\"path\": %s},\n", q(logPath))
	if statusPort > 0 {
		fmt.Fprintf(&b, "    \"status_listen\": %s,\n", q(fmt.Sprintf("127.0.0.1:%d", statusPort)))
	}
	auditDir := dir
	if auditDir == "" {
		auditDir = starterAuditDir
	}
	ex := strings.NewReplacer("{AUDIT}", q(auditDir), "{AUDITFILE}", AuditFileName, "{REPLFILE}", ReplacementsFileName, "{EXCLUDE}", starterExclude(), "{MODULES}", starterModules())
	b.WriteString(ex.Replace(starterExamples))
	b.WriteString("    \"mode\": \"enforce\"\n  }")
	for i, p := range StarterPorts(statusPort) {
		a := StarterProviders[i]
		if i == 0 {
			b.WriteString(", // _default")
		} else {
			b.WriteString(",")
		}
		b.WriteString("\n")
		if a.Clients != "" {
			fmt.Fprintf(&b, "  // Clients: %s\n", a.Clients)
		}
		fmt.Fprintf(&b, "  %s: {\"listen\": %s, \"upstream\": %s}", q(a.Name), q(fmt.Sprintf("127.0.0.1:%d", p)), q(a.Upstream))
	}
	b.WriteString("\n}\n")
	return []byte(b.String())
}

// Default log file name and, without a known directory, the audit directory of
// the starter examples.
const (
	starterLogFile  = "ailter.log"
	starterAuditDir = "audit"
)

// The explanatory comment lines start with a letter; the example lines start
// with a quote, a bracket or two spaces after "// " (a test switches them all
// on and loads the result).
const starterHeader = `{
  // AIlter config. Comments (// and /* */) are allowed, trailing commas are allowed.
  // Every top-level key except "_default" is a named config: one proxy with its own port
  // and upstream. "_default" holds the values shared by all of them.
  // Full reference: docs/MANUAL.md (Configuration). Changes need a restart.
`

const starterExamples = `    // Switch an example on by removing the "// " in front of its lines
    // (the "modules" braces are already on; uncomment only the entity lines).
    // Nothing is filtered unless "modules" lists entities or "custom" has some.
    // Texts that are never redacted: an exact text, or "re:" plus a regular expression.
    // "allow": ["support@mycompany.com", "re:^\\+7 ?800"],
{EXCLUDE}{MODULES}    // Your own words and patterns.
    // "custom": [
    //   {"name": "client", "label": "CLIENT", "literals": ["Acme Corp", "Ivan Petrov"]},
    //   {"name": "project", "patterns": ["\\bPRJ-[0-9]{4}\\b"], "action": "block", "priority": 95}
    // ], // custom
    // Audit: "path" is a directory; {AUDITFILE} in it lists what was redacted (it does not contain the values).
    // Entry "fingerprint" adds an 8-hex code of each value to the items ("detail").
    // Entry "replacements" writes the original value of every replacement to {REPLFILE} in that directory
    // (sensitive, mode 0600); it needs "path", implies "fingerprint", and its lines start with the same code.
    // "audit": {"path": {AUDIT}, "detail": true, "fingerprint": false, "replacements": false},
    // Largest request body that is scanned, in MiB.
    // "max_body_mb": 8,
    // Send traffic to the upstream through a proxy: "env", an http(s):// or socks5h:// URL.
    // "network": {"proxy": "env"},
    // Mode: "enforce" redacts; "dry_run" only logs what would be redacted.
`

// starterExclude is the commented "exclude" example: every built-in exclusion.
func starterExclude() string {
	names := make([]string, 0, len(modules.ExclusionNames()))
	for _, n := range modules.ExclusionNames() {
		names = append(names, strconv.Quote(string(n)))
	}
	return "    // Exclusions: texts of these kinds are never redacted (names are in docs/MANUAL.md, \"Entities\").\n" +
		"    // uuid and hex_hash are on by default; setting \"exclude\" replaces that list.\n" +
		"    // \"exclude\": [" + strings.Join(names, ", ") + "],\n"
}

// starterLive lists the entities the starter switches on; the others are
// commented examples.
var starterLive = map[modules.EntityName]bool{modules.Email: true, modules.Token: true}

// starterModules is the "modules" part of the starter, built from the module
// catalogue: one line per entity with its action and params (or the module's
// ExampleParams), so a new module shows up on its own. Entities are off until
// listed, so only the starterLive entities are live lines; the rest are commented.
func starterModules() string {
	var b strings.Builder
	b.WriteString("    // Entities are off until they are listed here. Per entity: \"redact\", \"block\", \"off\", or an object\n")
	b.WriteString("    // with params. Below is every entity with its action and params; uncomment a line to turn that entity on.\n")
	b.WriteString("    \"modules\": {\n")
	for _, s := range modules.Catalogue() {
		pre := "    //   "
		if starterLive[s.Name] {
			pre = "      "
		}
		fmt.Fprintf(&b, "%s// %s\n", pre, s.Doc)
		fmt.Fprintf(&b, "%s%q: {\"action\": %q", pre, s.Name, string(s.Action))
		params := s.Params
		if s.ExampleParams != nil {
			params = s.ExampleParams
		}
		if params != nil {
			if j, err := json.Marshal(params()); err == nil {
				fmt.Fprintf(&b, ", \"params\": %s", j)
			}
		}
		b.WriteString("},\n")
	}
	b.WriteString("    }, // modules\n")
	return b.String()
}
