package config

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rule sorts mail: when every condition matches a message, it is moved to
// Move or, with Delete, to the Trash.
type Rule struct {
	Name   string      `yaml:"name"`
	When   []Condition `yaml:"when"`
	Move   string      `yaml:"move"`
	Delete bool        `yaml:"delete"`

	unknown string // a key not above, reported by validateRules
}

// Condition is one test of a rule: Regex on the Headers named (every
// header when none is), or Body on the message text, or Any on every
// header and the text.
type Condition struct {
	Headers []string `yaml:"headers"`
	Regex   string   `yaml:"regex"`
	Body    string   `yaml:"body"`
	Any     string   `yaml:"any"`

	unknown string // a key not above, reported by validateRules
}

// unknownKey is the first key of a mapping outside known, "" when none is.
func unknownKey(n *yaml.Node, known ...string) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i].Value
		found := false
		for _, want := range known {
			found = found || k == want
		}
		if !found {
			return k
		}
	}
	return ""
}

// UnmarshalYAML notes a misspelt key for validateRules to report with the
// account and rule it is in.
func (r *Rule) UnmarshalYAML(n *yaml.Node) error {
	type plain Rule
	if err := n.Decode((*plain)(r)); err != nil {
		return err
	}
	r.unknown = unknownKey(n, "name", "when", "move", "delete")
	return nil
}

// UnmarshalYAML notes a misspelt key, as Rule's does.
func (c *Condition) UnmarshalYAML(n *yaml.Node) error {
	type plain Condition
	if err := n.Decode((*plain)(c)); err != nil {
		return err
	}
	c.unknown = unknownKey(n, "headers", "regex", "body", "any")
	return nil
}

// validateRules checks an account's rules.
func validateRules(a *Account) error {
	seen := map[string]bool{}
	for i, r := range a.Rules {
		label := fmt.Sprintf("rule #%d", i+1)
		if r.Name != "" {
			label = fmt.Sprintf("rule %q", r.Name)
		}
		fail := func(format string, args ...any) error {
			return fmt.Errorf("account %q: %s: %s", a.Name, label, fmt.Sprintf(format, args...))
		}
		switch {
		case r.unknown != "":
			return fail("unknown key %q", r.unknown)
		case strings.TrimSpace(r.Name) == "":
			return fail("needs a name")
		case seen[r.Name]:
			return fail("duplicate rule name")
		case len(r.When) == 0:
			return fail("no condition (when:)")
		case r.Move != "" && r.Delete:
			return fail("move or delete, not both")
		case r.Move == "" && !r.Delete:
			return fail("needs move or delete")
		}
		seen[r.Name] = true
		for j, c := range r.When {
			if c.unknown != "" {
				return fail("condition %d: unknown key %q", j+1, c.unknown)
			}
			kinds := 0
			for _, s := range []string{c.Regex, c.Body, c.Any} {
				if s != "" {
					kinds++
				}
			}
			if len(c.Headers) > 0 && c.Regex == "" {
				return fail("condition %d: headers needs regex", j+1)
			}
			if kinds != 1 {
				return fail("condition %d: one of regex, body or any", j+1)
			}
			for _, s := range []string{c.Regex, c.Body, c.Any} {
				if s == "" {
					continue
				}
				if _, err := regexp.Compile(s); err != nil {
					return fail("condition %d: %v", j+1, err)
				}
			}
		}
	}
	return nil
}
