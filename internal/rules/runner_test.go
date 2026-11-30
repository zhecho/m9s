package rules

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// fakeAcct is an IMAP-like account: messages move one at a time.
type fakeAcct struct {
	msync.Account
	mu      sync.Mutex
	calls   []string
	folders []string
	moveErr error // returned by the next Move, then cleared
	body    map[string]string
}

func (f *fakeAcct) record(c string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
}

func (f *fakeAcct) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeAcct) TrashFolderName() string  { return "Trash" }
func (f *fakeAcct) DraftsFolderName() string { return "Drafts" }

func (f *fakeAcct) AllFolders() []*mail.Folder {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*mail.Folder
	for _, n := range f.folders {
		out = append(out, &mail.Folder{Name: n, Delimiter: "/"})
	}
	return out
}
func (f *fakeAcct) IsSystemFolder(string) bool                         { return false }
func (f *fakeAcct) CreateFolder(context.Context, string) error         { return nil }
func (f *fakeAcct) RenameFolder(context.Context, string, string) error { return nil }
func (f *fakeAcct) DeleteFolder(context.Context, string) error         { return nil }
func (f *fakeAcct) Archive(context.Context, string, string) error      { return nil }
func (f *fakeAcct) MoveTargets(string) []string                        { return nil }
func (f *fakeAcct) FetchBody(_ context.Context, folder, id string) (*mail.Message, error) {
	f.record("FetchBody " + folder + " " + id)
	raw, ok := f.body[id]
	if !ok {
		return nil, errors.New("gone")
	}
	return mail.ParseMessage(&mail.Envelope{ID: id}, []byte(raw)), nil
}

func (f *fakeAcct) Move(_ context.Context, folder, id, dest string) error {
	f.record("Move " + folder + " " + id + " " + dest)
	f.mu.Lock()
	defer f.mu.Unlock()
	err := f.moveErr
	f.moveErr = nil
	return err
}

func (f *fakeAcct) MoveToTrash(_ context.Context, folder, id string) error {
	f.record("MoveToTrash " + folder + " " + id)
	return nil
}

// fakeGmail has conversations.
type fakeGmail struct{ fakeAcct }

func (f *fakeGmail) Thread(context.Context, string) ([]*mail.Message, error) { return nil, nil }
func (f *fakeGmail) ModifyThread(_ context.Context, id string, add, remove []string) error {
	f.record("ModifyThread " + id + " +" + strings.Join(add, ",") + " -" + strings.Join(remove, ","))
	return nil
}
func (f *fakeGmail) TrashThread(_ context.Context, id string) error {
	f.record("TrashThread " + id)
	return nil
}
func (f *fakeGmail) TrashThreadsMany(_ context.Context, ids []string, progress func(int)) map[string]error {
	f.record("TrashThreadsMany " + strings.Join(ids, ","))
	progress(len(ids))
	return nil
}

var (
	_ msync.FolderAdmin       = (*fakeAcct)(nil)
	_ msync.Mover             = (*fakeAcct)(nil)
	_ msync.Threads           = (*fakeGmail)(nil)
	_ msync.BulkThreadTrasher = (*fakeGmail)(nil)
)

type hookLog struct {
	mu                   sync.Mutex
	logs, warns, summary []string
	acting               []int
}

func (h *hookLog) hooks() Hooks {
	return Hooks{
		Log:  func(l string) { h.mu.Lock(); h.logs = append(h.logs, l); h.mu.Unlock() },
		Warn: func(w string) { h.mu.Lock(); h.warns = append(h.warns, w); h.mu.Unlock() },
		Acting: func(_ string, n int) func() {
			h.mu.Lock()
			h.acting = append(h.acting, n)
			h.mu.Unlock()
			return func() {}
		},
		Summary: func(_, s string) { h.mu.Lock(); h.summary = append(h.summary, s); h.mu.Unlock() },
	}
}

const acctName = "a"

func newsRule() config.Rule {
	return config.Rule{Name: "newsletters", When: []config.Condition{{Headers: []string{"From"}, Regex: "news@"}}, Move: "Newsletters"}
}

func junkRule() config.Rule {
	return config.Rule{Name: "junk", When: []config.Condition{{Headers: []string{"Subject"}, Regex: "(?i)casino"}}, Delete: true}
}

func inboxEnv(id string, sortKey int64, fromEmail, subject string) *mail.Envelope {
	return &mail.Envelope{ID: id, SortKey: sortKey, MessageID: "mid-" + id, Subject: subject,
		From: []mail.Address{{Email: fromEmail}}}
}

// harness: a store with one old INBOX row and a runner over acct.
func harness(t *testing.T, acct msync.Account, rules ...config.Rule) (*Runner, *store.Store, *hookLog) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("old", 10, "news@x.io", "old news")})
	h := &hookLog{}
	r := NewRunner(st, h.hooks())
	r.SetAccount(acctName, acct, Compile(rules))
	return r, st, h
}

func run(r *Runner) { r.runOnce(context.Background(), acctName) }

func TestRunner_firstRunTakesBaselineAndActsOnNothingOld(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f, newsRule())
	run(r)
	if calls := f.called(); len(calls) != 0 {
		t.Fatalf("old mail acted on: %v", calls)
	}
	if b, ok := st.RulesBaseline(acctName); !ok || b != 10 {
		t.Fatalf("baseline %d %v", b, ok)
	}
}

func TestRunner_movesNewMatch(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, h := harness(t, f, newsRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "Weekly digest")})
	run(r)
	if !slices.Equal(f.called(), []string{"Move INBOX n1 Newsletters"}) {
		t.Fatalf("calls = %v", f.called())
	}
	if want := `[a] rule newsletters: moved "Weekly digest" from news@x.io to Newsletters`; !slices.Contains(h.logs, want) {
		t.Fatalf("logs = %q, want %q", h.logs, want)
	}
	if !slices.Equal(h.summary, []string{"Rules: 1 moved"}) || !slices.Equal(h.acting, []int{1}) {
		t.Fatalf("summary %q acting %v", h.summary, h.acting)
	}
	run(r) // seen: nothing again
	if len(f.called()) != 1 {
		t.Fatalf("acted twice: %v", f.called())
	}
}

func TestRunner_deleteGoesToTrash(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX"}}
	r, st, h := harness(t, f, junkRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("j", 20, "x@y.z", "Casino night")})
	run(r)
	if !slices.Equal(f.called(), []string{"MoveToTrash INBOX j"}) || !slices.Equal(h.summary, []string{"Rules: 1 to Trash"}) {
		t.Fatalf("calls %v summary %q", f.called(), h.summary)
	}
	if want := `[a] rule junk: moved "Casino night" from x@y.z to Trash`; !slices.Contains(h.logs, want) {
		t.Fatalf("logs = %q", h.logs)
	}
}

func TestRunner_movedBackStays(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f, newsRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	_ = st.RemoveMessages(acctName, "INBOX", []string{"n1"})
	back := inboxEnv("n9", 30, "news@x.io", "d") // moved back: a new UID, the same Message-ID
	back.MessageID = "mid-n1"
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{back})
	run(r)
	if len(f.called()) != 1 {
		t.Fatalf("moved again: %v", f.called())
	}
}

func TestRunner_fetchesBodyWhenNeeded(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Bills"},
		body: map[string]string{"b1": "From: x@y.z\r\nSubject: s\r\n\r\nthe amount due is 3\r\n"}}
	rule := config.Rule{Name: "bills", When: []config.Condition{{Body: "amount due"}}, Move: "Bills"}
	r, st, _ := harness(t, f, rule)
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("b1", 20, "x@y.z", "s")})
	run(r)
	if !slices.Equal(f.called(), []string{"FetchBody INBOX b1", "Move INBOX b1 Bills"}) {
		t.Fatalf("calls = %v", f.called())
	}
}

func TestRunner_offRuleHoldsAndWarnsOnce(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX"}}
	catchAll := config.Rule{Name: "junk", When: []config.Condition{{Headers: []string{"From"}, Regex: "@"}}, Delete: true}
	r, st, h := harness(t, f, newsRule(), catchAll)
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	run(r)
	if len(f.called()) != 0 {
		t.Fatalf("held mail was acted on: %v", f.called())
	}
	if want := "rule newsletters off: no folder Newsletters on a"; !slices.Equal(h.warns, []string{want}) {
		t.Fatalf("warns = %q, want once %q", h.warns, want)
	}
	f.mu.Lock()
	f.folders = append(f.folders, "Newsletters")
	f.mu.Unlock()
	run(r)
	if !slices.Equal(f.called(), []string{"Move INBOX n1 Newsletters"}) {
		t.Fatalf("calls = %v", f.called())
	}
}

func TestRunner_failedActionRetried(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}, moveErr: errors.New("busy")}
	r, st, _ := harness(t, f, newsRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	run(r)
	run(r)
	if got := f.called(); !slices.Equal(got, []string{"Move INBOX n1 Newsletters", "Move INBOX n1 Newsletters"}) {
		t.Fatalf("calls = %v, want one failure then one success", got)
	}
}

func TestRunner_gmailWholeConversation(t *testing.T) {
	g := &fakeGmail{fakeAcct{folders: []string{"INBOX", "Newsletters"}}}
	r, st, _ := harness(t, g, newsRule(), junkRule())
	run(r)
	n := inboxEnv("n1", 20, "news@x.io", "d")
	n.ThreadID = "T1"
	j := inboxEnv("j1", 21, "z@z.z", "casino")
	j.ThreadID = "T2"
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{n, j})
	run(r)
	want := []string{"ModifyThread T1 +Newsletters -INBOX", "TrashThreadsMany T2"}
	if got := g.called(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func TestRunner_gmailEarliestRuleWins(t *testing.T) {
	g := &fakeGmail{fakeAcct{folders: []string{"INBOX", "Newsletters"}}}
	r, st, _ := harness(t, g, newsRule(), junkRule())
	run(r)
	j := inboxEnv("j1", 20, "z@z.z", "casino") // older message: the later rule
	j.ThreadID = "T"
	n := inboxEnv("n1", 21, "news@x.io", "d") // newer message: the earlier rule
	n.ThreadID = "T"
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{j, n})
	run(r)
	if got := g.called(); !slices.Equal(got, []string{"ModifyThread T +Newsletters -INBOX"}) {
		t.Fatalf("calls = %v", got)
	}
}

func TestRunner_noRulesStillRecords(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, _ := harness(t, f)
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	r.SetAccount(acctName, f, Compile([]config.Rule{newsRule()}))
	run(r)
	if len(f.called()) != 0 {
		t.Fatalf("mail from before the rules was acted on: %v", f.called())
	}
}

func TestRunner_kickRunsInTheBackground(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	r, st, h := harness(t, f, newsRule())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.Start(ctx)
	waitFor(t, "baseline", func() bool { _, ok := st.RulesBaseline(acctName); return ok })
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	r.Kick(acctName)
	waitFor(t, "summary", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return len(h.summary) == 1 })
}

func TestRunner_rulesMovingTo(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX"}}
	r, _, _ := harness(t, f, newsRule(), junkRule())
	if got := r.RulesMovingTo(acctName, "Newsletters"); !slices.Equal(got, []string{"newsletters"}) {
		t.Fatalf("RulesMovingTo = %v", got)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Review C1: the hooks are called with nothing held, so the UI may ask the
// runner (RulesMovingTo, SetAccount) while it waits for a hook to return.
func TestRunner_hooksRunWithNothingHeld(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "Newsletters"}}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("old", 10, "x@y.z", "old")})
	var r *Runner
	ask := func() {
		done := make(chan struct{})
		go func() {
			r.RulesMovingTo(acctName, "Newsletters")
			r.SetAccount(acctName, f, Compile([]config.Rule{newsRule()}))
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("the runner held a lock while calling a hook")
		}
	}
	r = NewRunner(st, Hooks{Summary: func(string, string) { ask() }, Warn: func(string) { ask() }})
	r.SetAccount(acctName, f, Compile([]config.Rule{newsRule()}))
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
}

// Review I2: before the account's folders are known, a run does nothing:
// no false "off" warning, nothing held as seen.
func TestRunner_waitsForTheFolderList(t *testing.T) {
	f := &fakeAcct{}
	r, st, h := harness(t, f, newsRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	if len(h.warns) != 0 || len(f.called()) != 0 {
		t.Fatalf("warns %q calls %v before the folders were known", h.warns, f.called())
	}
	f.mu.Lock()
	f.folders = []string{"INBOX", "Newsletters"}
	f.mu.Unlock()
	run(r)
	if !slices.Equal(f.called(), []string{"Move INBOX n1 Newsletters"}) {
		t.Fatalf("calls = %v", f.called())
	}
}

// The automatic run's warning suggests the folder meant, too.
func TestRunner_offRuleWarningSuggestsFolder(t *testing.T) {
	f := &fakeAcct{folders: []string{"INBOX", "newsletters"}}
	r, st, h := harness(t, f, newsRule())
	run(r)
	_ = st.AddMessages(acctName, "INBOX", []*mail.Envelope{inboxEnv("n1", 20, "news@x.io", "d")})
	run(r)
	if want := "rule newsletters off: no folder Newsletters on a (did you mean newsletters?)"; !slices.Equal(h.warns, []string{want}) {
		t.Fatalf("warns = %q, want %q", h.warns, want)
	}
}
