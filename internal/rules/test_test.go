package rules

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
)

func testRule(t *testing.T, r *Runner, folder string, cfg []config.Rule, target, limit int) TestResult {
	t.Helper()
	res, err := r.TestRule(context.Background(), acctName, folder, Compile(cfg), target, limit)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestTestRule_countsMatchesAndFirst(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f, newsRule())
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{
		inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("n2", 21, "news@x.io", "b"),
		inboxEnv("n3", 22, "news@x.io", "c"), inboxEnv("u1", 23, "me@y.z", "hi"),
	})
	res := testRule(t, r, "INBOX", []config.Rule{newsRule()}, 0, 2)
	if res.Units != 5 || res.Matches != 4 || len(res.First) != 2 {
		t.Fatalf("res = %+v", res)
	}
}

func TestTestRule_earlierRuleTakesFirst(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "Casino night")})
	res := testRule(t, r, "INBOX", []config.Rule{junkRule(), newsRule()}, 1, 10)
	if res.Matches != 1 || res.Earlier["junk"] != 1 || !slices.Equal(res.EarlierOrder, []string{"junk"}) {
		t.Fatalf("res = %+v", res) // "old" matches; n1 is junk's
	}
}

func TestTestRule_countsMailAlreadyInFolderAndMissingFolder(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f)
	_ = st.AddMessages(acctName, "Newsletters", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a")})
	res := testRule(t, r, "Newsletters", []config.Rule{newsRule()}, 0, 10)
	if res.Matches != 1 || res.AlreadyThere != 1 {
		t.Fatalf("res = %+v", res)
	}
	f.folders = []string{"INBOX"}
	res = testRule(t, r, "INBOX", []config.Rule{newsRule()}, 0, 10)
	if res.Matches != 1 || res.AlreadyThere != 0 {
		t.Fatalf("missing folder: res = %+v", res)
	}
}

func TestTestRule_notChecked(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Bills"}}
	r, st, _ := harness(t, f)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("u1", 20, "x@y.z", "hello")})
	bills := config.Rule{Name: "bills", When: []config.Condition{{Body: "due"}}, Move: "Bills"}
	res := testRule(t, r, "INBOX", []config.Rule{bills}, 0, 10)
	if res.NotChecked != 2 || res.Matches != 0 {
		t.Fatalf("res = %+v", res)
	}
}

func TestTestRule_gmailCountsConversations(t *testing.T) {
	g := &fakeGmail{fakeAcct{folders: []string{"INBOX", "Newsletters"}}}
	r, st, _ := harness(t, g)
	a, b := inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("n2", 21, "news@x.io", "a")
	a.ThreadID, b.ThreadID = "T", "T"
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{a, b})
	res := testRule(t, r, "INBOX", []config.Rule{newsRule()}, 0, 10)
	if !res.Convs || res.Units != 2 || res.Matches != 2 { // "old" and T
		t.Fatalf("res = %+v", res)
	}
}

func TestTestRule_cancelled(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX"}}
	r, _, _ := harness(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.TestRule(ctx, acctName, "INBOX", Compile([]config.Rule{newsRule()}), 0, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

// dotAcct names folders with "." between levels.
type dotAcct struct{ fakeAcct }

func (d *dotAcct) AllFolders() []*mail.Folder {
	return []*mail.Folder{{Name: "INBOX", Delimiter: "."}, {Name: "Finance.Invoices", Delimiter: "."}}
}

func TestHasFolder(t *testing.T) {
	d := &dotAcct{}
	for move, want := range map[string]bool{"Finance/Invoices": true, "Finance.Invoices": true, "Nope": false} {
		if got := HasFolder(d, move); got != want {
			t.Errorf("HasFolder(%q) = %v", move, got)
		}
	}
}

// An earlier rule that needs a body not downloaded leaves the message
// undecided; one the tested rule matches is counted as not checked, never
// dropped.
func TestTestRule_earlierBodyRuleCountsNotChecked(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters", "Bills"}}
	r, st, _ := harness(t, f)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "a"), inboxEnv("n2", 21, "news@x.io", "b")})
	bills := config.Rule{Name: "bills", When: []config.Condition{{Body: "due"}}, Move: "Bills"}
	res := testRule(t, r, "INBOX", []config.Rule{bills, newsRule()}, 1, 10)
	if res.NotChecked != 3 { // n1, n2 and "old"
		t.Fatalf("res = %+v", res)
	}
}
