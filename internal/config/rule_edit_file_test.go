package config

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeRulesConfig(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(rulesYAML), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEditRulesFile_writesAndKeepsMode(t *testing.T) {
	path := writeRulesConfig(t, 0o600)
	changes, err := EditRulesFile(path, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(changes, []string{"rule c added"}) {
		t.Fatalf("changes = %q", changes)
	}
	cfg, err := Load(path)
	if err != nil || len(cfg.Accounts[0].Rules) != 3 {
		t.Fatalf("reload: %v, %+v", err, cfg)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
}

func TestEditRulesFile_refusesInvalidRule(t *testing.T) {
	path := writeRulesConfig(t, 0o644)
	dup := Rule{Name: "a", When: []Condition{{Any: "q"}}, Delete: true}
	_, err := EditRulesFile(path, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: dup})
	if err == nil || !strings.Contains(err.Error(), "duplicate rule name") {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != rulesYAML {
		t.Fatalf("file changed:\n%s", data)
	}
}

func TestEditRulesFile_refusesBadEdit(t *testing.T) {
	path := writeRulesConfig(t, 0o644)
	real := editRulesText
	t.Cleanup(func() { editRulesText = real })
	editRulesText = func(data []byte, e RuleEdit) ([]byte, []string, error) {
		out, changes, err := real(data, e)
		return bytes.Replace(out, []byte("  - name: other\n    imap: {}\n"), nil, 1), changes, err
	}
	_, err := EditRulesFile(path, RuleEdit{Account: "gmail", Op: RuleAdd, Rule: ruleC})
	if err == nil || err.Error() != "config check failed" {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != rulesYAML {
		t.Fatalf("file changed:\n%s", data)
	}
}
