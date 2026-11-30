package config

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// EditRulesText returns data with e made on the lines of e.Account's rules:
// a rule's lines run from its "-" to the end of its block; lines between
// rules (comments, blank lines) and every other line are kept as they are.
// It returns the change for the log.
func EditRulesText(data []byte, e RuleEdit) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("parsing config: %w", err)
	}
	acct, err := findAccount(&doc, e.Account)
	if err != nil {
		return nil, nil, err
	}
	if flowOrAlias(acct) {
		return nil, nil, ErrUnsupportedLayout
	}
	t := splitText(data)
	step := indentStep(acct)
	rulesKey, rules := mapGet(acct, "rules")
	var items []*yaml.Node
	switch {
	case rules == nil || isNull(rules):
	case rules.Kind == yaml.SequenceNode && !flowOrAlias(rules):
		items = rules.Content
	default:
		return nil, nil, ErrUnsupportedLayout
	}
	before := make([]Rule, len(items))
	for i, item := range items {
		if _, n := mapGet(item, "name"); n != nil {
			before[i].Name = n.Value
		}
	}
	if e.Expect != nil {
		names := make([]string, len(before))
		for i, r := range before {
			names[i] = r.Name
		}
		if !slices.Equal(names, e.Expect) {
			return nil, nil, ErrConfigChanged
		}
	}

	// block is rule i's first and last line and the indentation of its "-".
	block := func(i int) (first, last, indent int, err error) {
		if i < 0 || i >= len(items) {
			return 0, 0, 0, fmt.Errorf("rule %d not in config", i+1)
		}
		if flowOrAlias(items[i]) {
			return 0, 0, 0, ErrUnsupportedLayout
		}
		first, indent, err = t.dashOf(items[i])
		if err != nil {
			return 0, 0, 0, err
		}
		return first, t.blockEnd(first, indent), indent, nil
	}
	var edits []textEdit
	insertAfter := func(line int, lines []string) {
		edits = append(edits, textEdit{kind: editInsert, line: line, insert: lines})
	}
	remove := func(first, last int) {
		edits = append(edits, textEdit{kind: editDelete, line: first, last: last})
	}

	switch e.Op {
	case RuleAdd:
		switch {
		case len(items) > 0:
			_, last, indent, err := block(len(items) - 1)
			if err != nil {
				return nil, nil, err
			}
			insertAfter(last, ruleLines(e.Rule, indent, step))
		case rules != nil: // rules: with nothing under it
			insertAfter(rulesKey.Line-1, ruleLines(e.Rule, rulesKey.Column-1+step, step))
		default:
			line, indent, err := t.dashOf(acct)
			if err != nil {
				return nil, nil, err
			}
			keyIndent := acct.Column - 1
			lines := append([]string{strings.Repeat(" ", keyIndent) + "rules:"}, ruleLines(e.Rule, keyIndent+step, step)...)
			insertAfter(t.blockEnd(line, indent), lines)
		}
	case RuleReplace:
		first, last, indent, err := block(e.Index)
		if err != nil {
			return nil, nil, err
		}
		remove(first, last)
		insertAfter(first-1, ruleLines(e.Rule, indent, step))
	case RuleDelete:
		first, last, _, err := block(e.Index)
		if err != nil {
			return nil, nil, err
		}
		remove(first, last)
	case RuleSwap:
		aFirst, aLast, _, err := block(e.Index)
		if err != nil {
			return nil, nil, err
		}
		bFirst, bLast, _, err := block(e.Index + 1)
		if err != nil {
			return nil, nil, err
		}
		aLines := slices.Clone(t.lines[aFirst : aLast+1])
		bLines := slices.Clone(t.lines[bFirst : bLast+1])
		remove(bFirst, bLast)
		insertAfter(bFirst-1, aLines)
		remove(aFirst, aLast)
		insertAfter(aFirst-1, bLines)
	default:
		return nil, nil, fmt.Errorf("unknown rule edit %d", e.Op)
	}
	t.apply(edits)
	return t.bytes(), []string{e.Change(before)}, nil
}
