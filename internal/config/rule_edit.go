package config

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// RuleOp is what a RuleEdit does.
type RuleOp int

const (
	RuleAdd     RuleOp = iota // Rule goes after the last rule
	RuleReplace               // Rule takes the place of rule Index
	RuleDelete                // rule Index goes
	RuleSwap                  // rules Index and Index+1 change places
)

// RuleEdit is one rule change made in m9s, on the Rules screen.
type RuleEdit struct {
	Account string // the account's name:
	Op      RuleOp
	Index   int
	Rule    Rule
	// Expect names the account's rules as m9s holds them; the file must
	// have the same, or the edit could land on another rule. nil: unchecked.
	Expect []string
}

// ErrConfigChanged is a config file whose rules are not the ones m9s holds:
// it was edited outside m9s.
var ErrConfigChanged = errors.New("the config file changed since m9s loaded it: restart m9s or edit it with :config")

// Apply makes e on a's rules. The slice is new; an empty result is nil, as
// an empty rules: decodes.
func (e RuleEdit) Apply(a *Account) {
	rules := slices.Clone(a.Rules)
	switch e.Op {
	case RuleAdd:
		rules = append(rules, e.Rule)
	case RuleReplace:
		rules[e.Index] = e.Rule
	case RuleDelete:
		rules = slices.Delete(rules, e.Index, e.Index+1)
	case RuleSwap:
		rules[e.Index], rules[e.Index+1] = rules[e.Index+1], rules[e.Index]
	}
	if len(rules) == 0 {
		rules = nil
	}
	a.Rules = rules
}

// Change is the log text of e made on rules (the rules before it): a swap
// names the rule that moves up.
func (e RuleEdit) Change(rules []Rule) string {
	name := func(i int) string {
		if i >= 0 && i < len(rules) {
			return rules[i].Name
		}
		return ""
	}
	switch e.Op {
	case RuleAdd:
		return "rule " + e.Rule.Name + " added"
	case RuleReplace:
		return "rule " + e.Rule.Name + " changed"
	case RuleDelete:
		return "rule " + name(e.Index) + " deleted"
	default:
		return "rule " + name(e.Index+1) + " moved up"
	}
}

// ValidateRules checks rules as the config load does, with its messages.
func ValidateRules(account string, rules []Rule) error {
	return validateRules(&Account{Name: account, Rules: rules})
}

// flowSafe reports a header name written plain in a flow list.
func flowSafe(v string) bool {
	return plainSafe(v) && !strings.ContainsAny(v, ",[]{}#")
}

// ruleLines is r written as YAML lines, its "- name:" at indent and each
// level step further in.
func ruleLines(r Rule, indent, step int) []string {
	pad := func(n int) string { return strings.Repeat(" ", n) }
	quoted := func(v string) string { return scalarText(v, yaml.SingleQuotedStyle) }
	key := indent + 2 // the rule's keys line up after "- "
	lines := []string{pad(indent) + "- name: " + scalarText(r.Name, 0), pad(key) + "when:"}
	item, inner := key+step, key+step+2
	for _, c := range r.When {
		switch {
		case c.Body != "":
			lines = append(lines, pad(item)+"- body: "+quoted(c.Body))
		case c.Any != "":
			lines = append(lines, pad(item)+"- any: "+quoted(c.Any))
		case len(c.Headers) > 0:
			names := make([]string, len(c.Headers))
			for i, h := range c.Headers {
				names[i] = h
				if !flowSafe(h) {
					names[i] = strconv.Quote(h)
				}
			}
			lines = append(lines, pad(item)+"- headers: ["+strings.Join(names, ", ")+"]",
				pad(inner)+"regex: "+quoted(c.Regex))
		default:
			lines = append(lines, pad(item)+"- regex: "+quoted(c.Regex))
		}
	}
	if r.Delete {
		return append(lines, pad(key)+"delete: true")
	}
	return append(lines, pad(key)+"move: "+scalarText(r.Move, 0))
}
