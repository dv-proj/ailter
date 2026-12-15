package config

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/dv-proj/ailter/internal/filter"
	"github.com/dv-proj/ailter/internal/modules"
)

var (
	labelRe  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,15}$`)
	customRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)
)

func (c *Config) build() error {
	if _, err := filter.NewAllowList(c.Allow, nil); err != nil {
		return fmt.Errorf("config: allow%v", err)
	}
	for i, x := range c.Exclude {
		if !slices.Contains(modules.ExclusionNames(), modules.ExclusionName(x)) {
			return fmt.Errorf("config: exclude[%d]: unknown exclusion %q (available: %v)", i, x, modules.ExclusionNames())
		}
	}
	builtin := map[string]bool{}
	for _, n := range modules.Names() {
		builtin[string(n)] = true
	}
	var unknown []string
	for n := range c.Modules {
		if !builtin[n] {
			unknown = append(unknown, n)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("config: modules.%s: unknown module (available: %v)", unknown[0], modules.Names())
	}

	if len(c.JSON.SecretKeys) > 0 && c.Modules[string(modules.Token)].Action == filter.ActionOff {
		c.warnings = append(c.warnings, "json.secret_keys has no effect while modules.token is off")
	}

	rb := &ruleBuilder{c: c, builtin: builtin, labels: map[string]string{},
		opts: filter.Options{
			Placeholder: c.Placeholder, SkipKeys: c.JSON.SkipKeys, SecretKeys: c.JSON.SecretKeys,
			SkipBase64Min: c.JSON.SkipBase64Min, EmbeddedDepth: c.JSON.EmbeddedDepth,
			KeyMinLen: filter.DefaultKeyMinLen, CacheBytes: c.CacheMB << 20,
		}}
	if err := rb.buildModules(); err != nil {
		return err
	}
	if err := rb.buildCustom(); err != nil {
		return err
	}
	for _, x := range c.Exclude {
		m, err := modules.BuildExclusion(modules.ExclusionName(x))
		if err != nil {
			return fmt.Errorf("config: exclude: %v", err)
		}
		rb.rules = append(rb.rules, filter.Rule{Mod: m, Action: filter.ActionPass, Priority: modules.ExclusionPriority})
	}
	c.rules, c.opts = rb.rules, rb.opts
	if !slices.ContainsFunc(rb.rules, func(r filter.Rule) bool { return r.Action != filter.ActionPass }) {
		c.warnings = append(c.warnings, warnNothingFiltered)
	}
	// Fail early on engine-level problems (placeholder, labels).
	if _, err := filter.NewEngine(rb.rules, rb.opts); err != nil {
		return fmt.Errorf(errConfigFmt, err)
	}
	return nil
}

// warnNothingFiltered is the warning of a config with no active entity.
const warnNothingFiltered = `no modules enabled, nothing is filtered: list entities in "modules" (for example "email": "redact") or add custom entities`

// ruleBuilder collects the filter rules of the built-in and custom entities
// while build() validates them.
type ruleBuilder struct {
	c       *Config
	builtin map[string]bool   // built-in entity names
	labels  map[string]string // label -> entity
	rules   []filter.Rule
	opts    filter.Options
}

func (rb *ruleBuilder) claim(field, label, entity string) error {
	if prev, ok := rb.labels[label]; ok {
		return fmt.Errorf("config: %s: duplicate label %q (also used by %s)", field, label, prev)
	}
	rb.labels[label] = entity
	return nil
}

func (rb *ruleBuilder) allowFor(field string, own []string, norm func(string) string) (*filter.AllowList, error) {
	if _, err := filter.NewAllowList(own, norm); err != nil {
		return nil, fmt.Errorf("config: %s%v", field, err)
	}
	all := append(append([]string{}, rb.c.Allow...), own...)
	al, err := filter.NewAllowList(all, norm)
	if err != nil {
		return nil, fmt.Errorf("config: %s%v", field, err)
	}
	return al, nil
}

func checkAction(field string, a filter.Action) error {
	if !a.Valid() {
		return fmt.Errorf("config: %s: %q must be redact, block or off", field, a)
	}
	return nil
}

func checkPrio(field string, p *int) error {
	if p != nil && (*p < 1 || *p > 999) {
		return fmt.Errorf("config: %s: %d must be in 1..999", field, *p)
	}
	return nil
}

// buildModules validates and builds the rules of the built-in entities.
func (rb *ruleBuilder) buildModules() error {
	c := rb.c
	for _, spec := range modules.Catalogue() {
		f := "modules." + string(spec.Name)
		mc, listed := c.Modules[string(spec.Name)]
		act := mc.Action
		if act == "" {
			act = spec.Action
		}
		if err := checkAction(f+".action", act); err != nil {
			return err
		}
		if err := checkPrio(f+".priority", mc.Priority); err != nil {
			return err
		}
		label := mc.Label
		if label == "" {
			label = spec.Label
		} else if !labelRe.MatchString(label) {
			return fmt.Errorf("config: %s.label: %q must match %s", f, label, labelRe)
		}
		mod, err := modules.Build(spec.Name, mc.Params)
		if err != nil {
			return fmt.Errorf("config: %s.params: %v", f, err)
		}
		if act == filter.ActionOff || !listed { // an entity that is not listed is off
			continue
		}
		if err := rb.claim(f+".label", label, string(spec.Name)); err != nil {
			return err
		}
		al, err := rb.allowFor(f+".allow", mc.Allow, spec.Norm)
		if err != nil {
			return err
		}
		prio := spec.Priority
		if mc.Priority != nil {
			prio = *mc.Priority
		}
		if k, ok := mod.(interface{ KeyMinLen() int }); ok {
			rb.opts.KeyMinLen = k.KeyMinLen()
		}
		rb.rules = append(rb.rules, filter.Rule{Mod: mod, Label: label, Action: act,
			Priority: prio, GenericPriority: spec.GenericPriority, Allow: al})
	}
	return nil
}

// buildCustom validates and builds the rules of the custom entities.
func (rb *ruleBuilder) buildCustom() error {
	seen := map[string]bool{}
	for i, cu := range rb.c.Custom {
		f := fmt.Sprintf("custom[%d]", i)
		if !customRe.MatchString(cu.Name) {
			return fmt.Errorf("config: %s.name: %q must match %s", f, cu.Name, customRe)
		}
		if rb.builtin[cu.Name] {
			return fmt.Errorf("config: %s.name: %q is a built-in entity name", f, cu.Name)
		}
		if seen[cu.Name] {
			return fmt.Errorf("config: %s.name: duplicate custom entity %q", f, cu.Name)
		}
		seen[cu.Name] = true
		act := cu.Action
		if act == "" {
			act = filter.ActionRedact
		}
		if err := checkAction(f+".action", act); err != nil {
			return err
		}
		if err := checkPrio(f+".priority", cu.Priority); err != nil {
			return err
		}
		label := cu.Label
		if label == "" {
			label = strings.ToUpper(cu.Name)
		}
		if !labelRe.MatchString(label) {
			if cu.Label == "" {
				return fmt.Errorf("config: %s: the default label %q (upper-cased name) must match %s; set \"label\" explicitly", f, label, labelRe)
			}
			return fmt.Errorf("config: %s.label: %q must match %s", f, label, labelRe)
		}
		mod, err := modules.BuildCustom(modules.CustomSpec{Name: cu.Name, Literals: cu.Literals,
			CaseSensitive: cu.CaseSensitive, Patterns: cu.Patterns})
		if err != nil {
			return fmt.Errorf("config: %s: %v", f, err)
		}
		if act == filter.ActionOff {
			continue
		}
		if err := rb.claim(f+".label", label, cu.Name); err != nil {
			return err
		}
		al, err := rb.allowFor(f+".allow", cu.Allow, nil)
		if err != nil {
			return err
		}
		prio := modules.CustomPriority
		if cu.Priority != nil {
			prio = *cu.Priority
		}
		rb.rules = append(rb.rules, filter.Rule{Mod: mod, Label: label, Action: act,
			Priority: prio, GenericPriority: prio, Allow: al})
	}
	return nil
}
