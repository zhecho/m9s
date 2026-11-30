package view

import (
	"reflect"
	"slices"
	"testing"

	"github.com/zhecho/m9s/internal/config"
)

func TestFormOf_roundTrip(t *testing.T) {
	rules := []config.Rule{
		{Name: "a", When: []config.Condition{{Headers: []string{"From", "List-Id"}, Regex: "x"}}, Move: "News"},
		{Name: "b", When: []config.Condition{{Regex: "y"}, {Body: "z"}, {Any: "w"}}, Delete: true},
	}
	for _, r := range rules {
		if got := formOf(r).Rule(); !reflect.DeepEqual(got, r) {
			t.Errorf("round trip: %+v, want %+v", got, r)
		}
	}
}

func rowKinds(rows []formRow) []rowKind {
	var out []rowKind
	for _, r := range rows {
		out = append(out, r.Kind)
	}
	return out
}

func TestRuleForm_Rows(t *testing.T) {
	f := newRuleForm()
	want := []rowKind{rowName, rowMatch, rowHeaders, rowRegex, rowAddCond, rowAction, rowFolder, rowSave, rowCancel, rowRun, rowTest}
	if got := rowKinds(f.Rows()); !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	f.Conds[0].Kind = matchBody
	f.Trash = true
	want = []rowKind{rowName, rowMatch, rowRegex, rowAddCond, rowAction, rowSave, rowCancel, rowRun, rowTest}
	if got := rowKinds(f.Rows()); !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	if rows := f.Rows(); rows[1].Cond != 0 || rows[0].Cond != -1 {
		t.Fatalf("cond indexes = %+v", rows)
	}
}

func TestRuleForm_RemoveCond(t *testing.T) {
	f := newRuleForm()
	if f.RemoveCond(0) || len(f.Conds) != 1 {
		t.Fatal("removed the last condition")
	}
	f.AddCond()
	f.Conds[1].Regex = "second"
	if !f.RemoveCond(0) || len(f.Conds) != 1 || f.Conds[0].Regex != "second" {
		t.Fatalf("conds = %+v", f.Conds)
	}
}

func TestRuleForm_keepsUnchangedMove(t *testing.T) {
	r := config.Rule{Name: "a", When: []config.Condition{{Any: "x"}}, Move: "Finance.Invoices"}
	if got := formOf(r).Rule().Move; got != "Finance.Invoices" {
		t.Fatalf("move = %q", got)
	}
}

func TestRuleForm_Equal(t *testing.T) {
	a, b := newRuleForm(), newRuleForm()
	if !a.Equal(b) {
		t.Fatal("equal forms differ")
	}
	b.Conds[0].Headers = append(b.Conds[0].Headers, "To")
	if a.Equal(b) || len(a.Conds[0].Headers) != 1 {
		t.Fatal("forms share headers or compare equal")
	}
}

func TestRegexError(t *testing.T) {
	if regexError("a|b") != "" || regexError("(") == "" {
		t.Fatal("regexError")
	}
}
