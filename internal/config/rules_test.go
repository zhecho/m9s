package config_test

import (
	"strings"
	"testing"

	"github.com/zhecho/m9s/internal/config"
)

func rulesConfig(rules string) string {
	return `
accounts:
  - name: gmail
    imap:
      host: imap.example.com
      user: me@example.com
    rules:
` + rules
}

const exampleRules = `
      - name: newsletters
        when:
          - headers: [From, List-Id]
            regex: '(?i)substack\.com|@news\.'
        move: Newsletters
      - name: invoices
        when:
          - headers: [Subject]
            regex: '(?i)invoice|receipt'
          - body: '(?i)amount due'
        move: Finance/Invoices
      - name: junk
        when:
          - any: '(?i)casino|crypto giveaway'
        delete: true
`

func TestRules_parse(t *testing.T) {
	cfg, err := config.LoadFromBytes([]byte(rulesConfig(exampleRules)))
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg.Accounts[0].Rules
	if len(rules) != 3 {
		t.Fatalf("rules = %d, want 3", len(rules))
	}
	if r := rules[0]; r.Name != "newsletters" || r.Move != "Newsletters" || len(r.When) != 1 ||
		strings.Join(r.When[0].Headers, ",") != "From,List-Id" || r.When[0].Regex == "" {
		t.Errorf("rule 0 = %+v", r)
	}
	if len(rules[1].When) != 2 || rules[1].When[1].Body != "(?i)amount due" {
		t.Errorf("rule 1 = %+v", rules[1])
	}
	if !rules[2].Delete || rules[2].When[0].Any == "" {
		t.Errorf("rule 2 = %+v", rules[2])
	}
}

func TestRules_errors(t *testing.T) {
	for _, tt := range []struct{ name, rules, want string }{
		{"bad regex", `
      - name: x
        when: [{regex: '('}]
        move: A
`, "error parsing regexp"},
		{"no condition", `
      - name: x
        move: A
`, "no condition"},
		{"move and delete", `
      - name: x
        when: [{body: a}]
        move: A
        delete: true
`, "move or delete, not both"},
		{"neither", `
      - name: x
        when: [{body: a}]
`, "needs move or delete"},
		{"duplicate", `
      - name: x
        when: [{body: a}]
        move: A
      - name: x
        when: [{body: b}]
        move: B
`, "duplicate rule"},
		{"headers without regex", `
      - name: x
        when: [{headers: [From]}]
        move: A
`, "headers needs regex"},
		{"two kinds in one condition", `
      - name: x
        when: [{body: a, any: b}]
        move: A
`, "one of regex, body or any"},
		{"unknown key", `
      - name: x
        when: [{body: a}]
        mvoe: A
`, `unknown key "mvoe"`},
		{"unknown condition key", `
      - name: x
        when: [{bodyy: a}]
        move: A
`, `unknown key "bodyy"`},
		{"no name", `
      - when: [{body: a}]
        move: A
`, "needs a name"},
	} {
		_, err := config.LoadFromBytes([]byte(rulesConfig(tt.rules)))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want it to contain %q", tt.name, err, tt.want)
			continue
		}
		if !strings.Contains(err.Error(), `account "gmail"`) {
			t.Errorf("%s: err = %v, want the account named", tt.name, err)
		}
	}
}
