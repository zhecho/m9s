package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const rulesYAML = "accounts:\n" +
	"  - name: gmail\n" +
	"    rules:\n" +
	"      # first\n" +
	"      - name: a\n" +
	"        when:\n" +
	"          - any: 'x' # inside a: lost on replace\n" +
	"        move: A\n" +
	"\n" +
	"      # second\n" +
	"      - name: b\n" +
	"        when:\n" +
	"          - any: 'y'\n" +
	"        delete: true\n" +
	"  - name: other\n" +
	"    imap: {}\n"

var ruleC = Rule{Name: "c", When: []Condition{{Any: "w"}}, Move: "C"}

// editRules runs EditRulesText and checks the result loads.
func editRules(t *testing.T, in string, e RuleEdit, change string) string {
	t.Helper()
	out, changes, err := EditRulesText([]byte(in), e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFromBytes(out); err != nil {
		t.Fatalf("output does not load: %v\n%s", err, out)
	}
	if !slices.Equal(changes, []string{change}) {
		t.Fatalf("changes = %q, want %q", changes, change)
	}
	return string(out)
}

func wantText(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestEditRulesText_replaceKeepsOtherLines(t *testing.T) {
	e := RuleEdit{Account: "gmail", Op: RuleReplace, Index: 0,
		Rule: Rule{Name: "a2", When: []Condition{{Regex: "z"}}, Move: "B"}}
	got := editRules(t, rulesYAML, e, "rule a2 changed")
	want := strings.Replace(rulesYAML,
		"      - name: a\n        when:\n          - any: 'x' # inside a: lost on replace\n        move: A\n",
		"      - name: a2\n        when:\n          - regex: 'z'\n        move: B\n", 1)
	wantText(t, got, want)
}

func TestEditRulesText_addAppendsAfterLastRule(t *testing.T) {
	got := editRules(t, rulesYAML, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC}, "rule c added")
	want := strings.Replace(rulesYAML, "        delete: true\n",
		"        delete: true\n      - name: c\n        when:\n          - any: 'w'\n        move: C\n", 1)
	wantText(t, got, want)
}

func TestEditRulesText_addWithoutRulesKey(t *testing.T) {
	got := editRules(t, rulesYAML, RuleEdit{Account: "other", Op: RuleAdd, Rule: ruleC}, "rule c added")
	want := rulesYAML + "    rules:\n      - name: c\n        when:\n          - any: 'w'\n        move: C\n"
	wantText(t, got, want)
}

func TestEditRulesText_addToNullRules(t *testing.T) {
	in := "accounts:\n  - name: gmail\n    rules:\n  - name: other\n"
	got := editRules(t, in, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC}, "rule c added")
	want := "accounts:\n  - name: gmail\n    rules:\n      - name: c\n        when:\n          - any: 'w'\n        move: C\n  - name: other\n"
	wantText(t, got, want)
}

func TestEditRulesText_deleteLastLeavesLoadableFile(t *testing.T) {
	once := editRules(t, rulesYAML, RuleEdit{Account: "gmail", Op: RuleDelete, Index: 0}, "rule a deleted")
	wantText(t, once, strings.Replace(rulesYAML,
		"      - name: a\n        when:\n          - any: 'x' # inside a: lost on replace\n        move: A\n", "", 1))
	twice := editRules(t, once, RuleEdit{Account: "gmail", Op: RuleDelete, Index: 0}, "rule b deleted")
	cfg, _ := LoadFromBytes([]byte(twice))
	if cfg.Accounts[0].Rules != nil {
		t.Fatalf("rules = %#v, want nil", cfg.Accounts[0].Rules)
	}
	if !strings.Contains(twice, "    rules:\n      # first\n\n      # second\n  - name: other\n") {
		t.Fatalf("comments not kept:\n%s", twice)
	}
}

func TestEditRulesText_swapKeepsCommentsInPlace(t *testing.T) {
	got := editRules(t, rulesYAML, RuleEdit{Account: "gmail", Op: RuleSwap, Index: 0}, "rule b moved up")
	want := "accounts:\n" +
		"  - name: gmail\n" +
		"    rules:\n" +
		"      # first\n" +
		"      - name: b\n" +
		"        when:\n" +
		"          - any: 'y'\n" +
		"        delete: true\n" +
		"\n" +
		"      # second\n" +
		"      - name: a\n" +
		"        when:\n" +
		"          - any: 'x' # inside a: lost on replace\n" +
		"        move: A\n" +
		"  - name: other\n" +
		"    imap: {}\n"
	wantText(t, got, want)
}

func TestEditRulesText_crlfAndNoFinalNewline(t *testing.T) {
	crlf := func(s string) string { return strings.TrimSuffix(strings.ReplaceAll(s, "\n", "\r\n"), "\r\n") }
	got := editRules(t, crlf(rulesYAML), RuleEdit{Account: "other", Op: RuleAdd, Rule: ruleC}, "rule c added")
	want := crlf(rulesYAML + "    rules:\n      - name: c\n        when:\n          - any: 'w'\n        move: C\n")
	wantText(t, got, want)
}

func TestEditRulesText_dashAtKeyColumn(t *testing.T) {
	in := "accounts:\n  - name: gmail\n    rules:\n    - name: a\n      when:\n        - any: 'x'\n      move: A\n"
	got := editRules(t, in, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC}, "rule c added")
	wantText(t, got, in+"    - name: c\n      when:\n        - any: 'w'\n      move: C\n")
}

func TestEditRulesText_refusesFlowAndAlias(t *testing.T) {
	flow := "accounts:\n  - name: gmail\n    rules: [{name: a, when: [{any: x}], move: A}]\n"
	alias := "accounts:\n  - name: gmail\n    rules:\n      - &r1\n        name: a\n        when:\n          - any: 'x'\n        move: A\n"
	for _, in := range []string{flow, alias} {
		for _, e := range []RuleEdit{
			{Account: "gmail", Op: RuleReplace, Index: 0, Rule: ruleC},
			{Account: "gmail", Op: RuleDelete, Index: 0},
		} {
			if _, _, err := EditRulesText([]byte(in), e); !errors.Is(err, ErrUnsupportedLayout) {
				t.Errorf("err = %v, want ErrUnsupportedLayout\n%s", err, in)
			}
		}
	}
	if _, _, err := EditRulesText([]byte(flow), RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC}); !errors.Is(err, ErrUnsupportedLayout) {
		t.Errorf("add to flow: err = %v", err)
	}
}

func TestEditRulesText_indexOutOfRange(t *testing.T) {
	_, _, err := EditRulesText([]byte(rulesYAML), RuleEdit{Account: "gmail", Op: RuleReplace, Index: 5, Rule: ruleC})
	if err == nil || err.Error() != "rule 6 not in config" {
		t.Fatalf("err = %v", err)
	}
	_, _, err = EditRulesText([]byte(rulesYAML), RuleEdit{Account: "gmail", Op: RuleSwap, Index: 1})
	if err == nil {
		t.Fatal("swap past the end: no error")
	}
}

// A file whose rules are no longer the ones m9s loaded is refused, so the
// edit never lands on another rule.
func TestEditRulesText_refusesFileChangedSinceLoad(t *testing.T) {
	for _, e := range []RuleEdit{
		{Account: "gmail", Op: RuleDelete, Index: 1, Expect: []string{"a", "x", "b"}},
		{Account: "gmail", Op: RuleAdd, Rule: ruleC, Expect: []string{"a"}},
	} {
		if _, _, err := EditRulesText([]byte(rulesYAML), e); !errors.Is(err, ErrConfigChanged) {
			t.Errorf("%+v: err = %v", e, err)
		}
	}
	e := RuleEdit{Account: "gmail", Op: RuleDelete, Index: 1, Expect: []string{"a", "b"}}
	if _, _, err := EditRulesText([]byte(rulesYAML), e); err != nil {
		t.Fatalf("matching file refused: %v", err)
	}
}
