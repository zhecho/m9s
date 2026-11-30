package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRuleEdit_Apply(t *testing.T) {
	a, b, c := Rule{Name: "a"}, Rule{Name: "b"}, Rule{Name: "c"}
	cases := []struct {
		e    RuleEdit
		in   []Rule
		want []Rule
	}{
		{RuleEdit{Op: RuleAdd, Rule: c}, []Rule{a, b}, []Rule{a, b, c}},
		{RuleEdit{Op: RuleAdd, Rule: c}, nil, []Rule{c}},
		{RuleEdit{Op: RuleReplace, Index: 1, Rule: c}, []Rule{a, b}, []Rule{a, c}},
		{RuleEdit{Op: RuleDelete, Index: 0}, []Rule{a, b}, []Rule{b}},
		{RuleEdit{Op: RuleDelete, Index: 0}, []Rule{a}, nil},
		{RuleEdit{Op: RuleSwap, Index: 0}, []Rule{a, b, c}, []Rule{b, a, c}},
	}
	for i, tc := range cases {
		acct := Account{Rules: tc.in}
		orig := slices.Clone(tc.in)
		tc.e.Apply(&acct)
		if !reflect.DeepEqual(acct.Rules, tc.want) {
			t.Errorf("%d: %v, want %v", i, acct.Rules, tc.want)
		}
		if !reflect.DeepEqual(tc.in, orig) {
			t.Errorf("%d: input changed", i)
		}
	}
}

func TestRuleEdit_Change(t *testing.T) {
	cases := map[string]RuleEdit{
		"rule c added":    {Op: RuleAdd, Rule: Rule{Name: "c"}},
		"rule c changed":  {Op: RuleReplace, Rule: Rule{Name: "c"}},
		"rule b deleted":  {Op: RuleDelete, Index: 1},
		"rule b moved up": {Op: RuleSwap, Index: 0},
	}
	rules := []Rule{{Name: "a"}, {Name: "b"}}
	for want, e := range cases {
		if got := e.Change(rules); got != want {
			t.Errorf("Change = %q, want %q", got, want)
		}
	}
}

func TestValidateRules_sameMessagesAsLoad(t *testing.T) {
	err := ValidateRules("gmail", []Rule{{Name: "x", When: []Condition{{Regex: "("}}, Move: "A"}})
	if err == nil || !strings.Contains(err.Error(), `account "gmail": rule "x": condition 1:`) {
		t.Fatal(err)
	}
	err = ValidateRules("gmail", []Rule{{Name: "x", When: []Condition{{Any: "a"}}, Move: "A"}, {Name: "x", When: []Condition{{Any: "a"}}, Delete: true}})
	if err == nil || !strings.Contains(err.Error(), "duplicate rule name") {
		t.Fatal(err)
	}
}

func TestRuleLines_shape(t *testing.T) {
	r := Rule{Name: "newsletters", When: []Condition{
		{Headers: []string{"From", "List-Id"}, Regex: `(?i)substack\.com|@news\.`},
		{Body: "it's due"}, {Regex: "x"}, {Any: "y"}}, Move: "Finance/Invoices"}
	want := []string{
		"    - name: newsletters",
		"      when:",
		"        - headers: [From, List-Id]",
		`          regex: '(?i)substack\.com|@news\.'`,
		"        - body: 'it''s due'",
		"        - regex: 'x'",
		"        - any: 'y'",
		"      move: Finance/Invoices",
	}
	if got := ruleLines(r, 4, 2); !slices.Equal(got, want) {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	d := ruleLines(Rule{Name: "yes: no", When: []Condition{{Any: "z"}}, Delete: true}, 0, 2)
	if d[0] != `- name: "yes: no"` || d[len(d)-1] != "  delete: true" {
		t.Fatal(d)
	}
}

func TestRuleLines_roundTrip(t *testing.T) {
	r := Rule{Name: "n", When: []Condition{{Headers: []string{"X,Odd", "From"}, Regex: `a'b\.`}}, Move: "M"}
	var got []Rule
	if err := yaml.Unmarshal([]byte(strings.Join(ruleLines(r, 0, 2), "\n")), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got[0], r) {
		t.Fatalf("%+v, want %+v", got[0], r)
	}
}
