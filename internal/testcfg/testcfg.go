// Package testcfg builds config documents for tests. An entity is active only
// when "modules" lists it, so most tests need a document that lists them all.
package testcfg

import (
	"encoding/json"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/modules"
)

// AllModules returns the config document doc (empty means "{}") with every
// built-in entity listed with the default action. Entries that doc lists
// itself are kept, so a test overrides single entities as before.
func AllModules(doc string) string {
	if doc == "" {
		doc = "{}"
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(doc), &top); err != nil {
		return doc // not an object: let the config parser report it
	}
	mods := map[string]json.RawMessage{}
	if raw, ok := top["modules"]; ok {
		if err := json.Unmarshal(raw, &mods); err != nil {
			return doc
		}
	}
	for _, n := range modules.Names() {
		if _, ok := mods[string(n)]; !ok {
			mods[string(n)] = json.RawMessage(`"` + string(filter.ActionRedact) + `"`)
		}
	}
	raw, _ := json.Marshal(mods)
	top["modules"] = raw
	out, _ := json.Marshal(top)
	return string(out)
}
