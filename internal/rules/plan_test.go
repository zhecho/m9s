package rules

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
)

func TestMakePlan_countsPerRuleAndNotChecked(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters", "Bills"}}
	bills := config.Rule{Name: "bills", When: []config.Condition{{Body: "due"}}, Move: "Bills"}
	r, st, _ := harness(t, f, newsRule(), junkRule(), bills)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{
		inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("j1", 21, "x@y.z", "casino"), inboxEnv("u1", 22, "x@y.z", "hello"),
	})
	p, err := r.MakePlan(acctName, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	// old and n1 are newsletters; j1 junk; u1 needs its body (not downloaded)
	if p.Units != 4 || p.Counts["newsletters"] != 2 || p.Counts["junk"] != 1 || p.NotChecked != 1 {
		t.Fatalf("plan = units %d counts %v notChecked %d", p.Units, p.Counts, p.NotChecked)
	}
	if names := ruleNames(p.Order); !slices.Equal(names, []string{"newsletters", "junk"}) {
		t.Fatalf("order = %v", names)
	}
}

func ruleNames(rs []*Rule) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return out
}

func TestMakePlan_skipsRuleMovingToSameFolder(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f, newsRule())
	_ = st.AddMessages(acctName, "Newsletters", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a")})
	p, _ := r.MakePlan(acctName, "Newsletters")
	if len(p.Steps) != 0 {
		t.Fatalf("steps = %d, want none", len(p.Steps))
	}
}

func TestMakePlan_gmailCountsConversations(t *testing.T) {
	g := &fakeGmail{fakeAcct{folders: []string{"INBOX", "Newsletters"}}}
	r, st, _ := harness(t, g, newsRule())
	a, b := inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("n2", 21, "news@x.io", "a")
	a.ThreadID, b.ThreadID = "T", "T"
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{a, b})
	p, _ := r.MakePlan(acctName, "INBOX")
	if p.Units != 2 || p.Counts["newsletters"] != 2 || len(p.Steps) != 2 { // "old" alone, and T
		t.Fatalf("plan = units %d counts %v steps %d", p.Units, p.Counts, len(p.Steps))
	}
}

func TestApply_movesAndInboxMarksSeen(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f, newsRule())
	_, _, _ = st.TakeRulesBaseline(acctName)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("o1", 21, "x@y.z", "b")})
	p, _ := r.MakePlan(acctName, "INBOX")
	reached := 0
	failed := r.Apply(context.Background(), p, func(n int) { reached += n })
	if len(failed) != 0 || reached != 2 {
		t.Fatalf("failed %v reached %d", failed, reached)
	}
	if got := f.called(); !slices.Contains(got, "Move INBOX n1 Newsletters") || !slices.Contains(got, "Move INBOX old Newsletters") {
		t.Fatalf("calls = %v", got)
	}
	if c, _ := st.RulesCandidates(acctName); len(c) != 0 {
		t.Fatalf("candidates after apply = %d, want none (all seen)", len(c))
	}
}

// Review I1: on the folder a rule moves to, that rule still wins its mail
// (nothing to do), so a rule below it does not take it.
func TestMakePlan_ownFolderRuleStillWins(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	catchAll := config.Rule{Name: "junk", When: []config.Condition{{Headers: []string{"From"}, Regex: "@"}}, Delete: true}
	r, st, _ := harness(t, f, newsRule(), catchAll)
	_ = st.AddMessages(acctName, "Newsletters", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a")})
	p, _ := r.MakePlan(acctName, "Newsletters")
	if len(p.Steps) != 0 {
		t.Fatalf("steps = %+v, want none: newsletters keeps its own mail", p.Steps)
	}
}

// Review (regraded Important): a plan whose rules need only the envelope
// reads no stored message: on a big folder that is the whole wait.
func TestMakePlan_envelopeRulesReadNoBodies(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r := NewRunner(st, Hooks{})
	r.SetAccount(acctName, f, Compile([]config.Rule{newsRule()}))
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a")})
	if err := st.PutBody(acctName, "INBOX", "n1", []byte("Subject: a\r\n\r\nx\r\n")); err != nil {
		t.Fatal(err)
	}
	// Gone from disk: a read would forget the body (MissingBodies lists it).
	if err := os.Remove(filepath.Join(dir, acctName, "INBOX", "n1.eml")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.MakePlan(acctName, "INBOX"); err != nil {
		t.Fatal(err)
	}
	if missing, _ := st.MissingBodies(acctName, "INBOX"); slices.Contains(missing, "n1") {
		t.Fatal("MakePlan read a body no rule needed")
	}
}

// A rule whose folder is missing is not silent: the plan names it, how much
// it matches, and the folder meant when only the case differs.
func TestMakePlan_offRuleReportedWithSuggestion(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Residential Services/SofiskaVoda"}}
	voda := config.Rule{Name: "voda", When: []config.Condition{{Headers: []string{"From"}, Regex: "voda"}}, Move: "Residential Services/Sofiskavoda"}
	r, st, _ := harness(t, f, voda)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("v1", 20, "e@voda.bg", "a"), inboxEnv("v2", 21, "e@voda.bg", "b")})
	p, err := r.MakePlan(acctName, "INBOX")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Steps) != 0 {
		t.Fatalf("steps = %d, want none: the folder is missing", len(p.Steps))
	}
	if len(p.Off) != 1 || p.Off[0].Rule.Name != "voda" || p.Off[0].Units != 2 {
		t.Fatalf("off = %+v, want voda with 2", p.Off)
	}
	want := `rule voda matches 2 messages, but there is no folder "Residential Services/Sofiskavoda" (did you mean "Residential Services/SofiskaVoda"?)`
	if got := p.Off[0].Text; got != want {
		t.Errorf("text =\n%s\nwant\n%s", got, want)
	}
}

// Without a folder of that name in another case there is no suggestion.
func TestMakePlan_offRuleWithoutSuggestion(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX"}}
	r, _, _ := harness(t, f, newsRule()) // the harness's "old" message is a newsletter
	p, _ := r.MakePlan(acctName, "INBOX")
	want := `rule newsletters matches 1 message, but there is no folder "Newsletters"`
	if len(p.Off) != 1 || p.Off[0].Text != want {
		t.Fatalf("off = %+v, want %q", p.Off, want)
	}
}
