package view

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// slowRules moves mail only once released (nil release: at once).
type slowRules struct {
	rulesStub
	release chan struct{}
}

func (s *slowRules) Move(ctx context.Context, folder, id, dest string) error {
	if s.release != nil {
		<-s.release
	}
	return s.rulesStub.Move(ctx, folder, id, dest)
}

// wiredRules is a wired app whose account has rules, set before the local
// copy is given, as at startup; INBOX holds one old message, the baseline.
func wiredRules(t *testing.T, stub *slowRules, rules ...config.Rule) (*RootApp, chan func(), *store.Store) {
	t.Helper()
	stub.delim = "/"
	ra := newWiredRootApp(t, "test")
	ra.manager.Active().Config.Rules = rules
	ra.engines["test"] = stub
	queued := make(chan func(), 64)
	ra.deliver = func(fn func()) { queued <- fn }
	st := store.NewMemory()
	ra.SetStore(st)
	t.Cleanup(ra.stopRules)
	// The server lists old before the folders arrive: they open INBOX, and
	// that load, finishing after AddMessages, would otherwise store an
	// empty Inbox over it and no baseline would ever be taken.
	old := []*mail.Envelope{{ID: "old", SortKey: 1, From: []mail.Address{{Email: "news@x.io"}}}}
	stub.setRows(old)
	folders, _ := stub.Folders(context.Background())
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: folders})
	_ = st.AddMessages("test", "INBOX", old)
	deadline := time.Now().Add(2 * time.Second)
	for _, ok := st.RulesBaseline("test"); !ok; _, ok = st.RulesBaseline("test") {
		if time.Now().After(deadline) {
			t.Fatal("no baseline taken")
		}
		time.Sleep(2 * time.Millisecond)
	}
	ra.uiApp.SetFocus(ra.folders)
	ra.setPane(paneFolders)
	return ra, queued, st
}

// setRows is what the stub's server lists, so a reload of a folder keeps
// what the test stored.
func (s *slowRules) setRows(rows []*mail.Envelope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows = append(s.rows, rows...)
}

// addNew stores rows in INBOX as new mail, listed by the server too.
func addNew(st *store.Store, stub *slowRules, rows []*mail.Envelope) {
	stub.setRows(rows)
	_ = st.AddMessages("test", "INBOX", rows)
}

func newsletter(id string, sortKey int64) []*mail.Envelope {
	return []*mail.Envelope{{ID: id, SortKey: sortKey, MessageID: id + "@x", Subject: "digest", From: []mail.Address{{Email: "news@x.io"}}}}
}

func TestRulesWiring_newInboxRowsAreSorted(t *testing.T) {
	stub := &slowRules{rulesStub: rulesStub{adminStub{all: []string{"INBOX", "Newsletters"}}}}
	ra, queued, st := wiredRules(t, stub, newsletterRule())
	addNew(st, stub, newsletter("n1", 2))
	runUntil(t, queued, "summary flash", flashIs(ra, "Rules: 1 moved"))
	stub.waitCall(t, "Move INBOX n1 Newsletters")
}

func TestRulesWiring_busyWhileActing(t *testing.T) {
	stub := &slowRules{rulesStub: rulesStub{adminStub{all: []string{"INBOX", "Newsletters"}}}, release: make(chan struct{})}
	ra, queued, st := wiredRules(t, stub, newsletterRule())
	ra.uiApp.StatusBar.SetBusyTiming(0, time.Millisecond)
	addNew(st, stub, newsletter("n1", 2))
	waitBusy(t, ra, "rules: moving 1…")
	close(stub.release)
	runUntil(t, queued, "summary flash", flashIs(ra, "Rules: 1 moved"))
	waitBusy(t, ra, "")
}

// A rename takes the rules that move to the folder along (in the running
// rules; with no config file, the bottom row says the file was not).
func TestRulesWiring_renameMovesRules(t *testing.T) {
	stub := &slowRules{rulesStub: rulesStub{adminStub{all: []string{"INBOX", "Newsletters"}}}}
	ra, queued, _ := wiredRules(t, stub, newsletterRule())
	ra.folders.SelectFolder("Newsletters")
	sendRune(ra, 'e')
	replacePrompt(ra, "News")
	runUntil(t, queued, "renamed flash", flashIs(ra,
		"Renamed Newsletters to News — config not updated (no config file); update folders.include and rules with :config"))
	if names := ra.rules.RulesMovingTo("test", "News"); !slices.Equal(names, []string{"newsletters"}) {
		t.Fatalf("rules moving to News: %v", names)
	}
}

func TestRulesWiring_createdFolderTurnsRuleOn(t *testing.T) {
	stub := &slowRules{rulesStub: rulesStub{adminStub{all: []string{"INBOX"}}}}
	ra, queued, st := wiredRules(t, stub, newsletterRule())
	addNew(st, stub, newsletter("n1", 2))
	runUntil(t, queued, "off warning", flashIs(ra, "rule newsletters off: no folder Newsletters on test"))
	sendRune(ra, 'n')
	pickParent(t, ra, "(top level)")
	replacePrompt(ra, "Newsletters")
	stub.waitCall(t, "CreateFolder Newsletters")
	runUntil(t, queued, "summary flash", flashIs(ra, "Rules: 1 moved"))
}

// keeperRules keeps the local copy itself, like Gmail and Outlook: the UI
// never writes its folder lists to the store.
type keeperRules struct{ slowRules }

func (s *keeperRules) KeepsStore() bool { return true }

// Review I2: mail that came before the folder list is sorted once the
// account announces its folders.
func TestRulesWiring_foldersUpdatedRunsTheRules(t *testing.T) {
	ks := &keeperRules{slowRules{rulesStub: rulesStub{adminStub{delim: "/"}}}}
	stub := &ks.slowRules
	ra := newWiredRootApp(t, "test")
	ra.manager.Active().Config.Rules = []config.Rule{newsletterRule()}
	ra.engines["test"] = ks
	queued := make(chan func(), 64)
	ra.deliver = func(fn func()) { queued <- fn }
	st := store.NewMemory()
	ra.SetStore(st)
	t.Cleanup(ra.stopRules)
	old := []*mail.Envelope{{ID: "old", SortKey: 1}}
	stub.setRows(old)
	_ = st.AddMessages("test", "INBOX", old)
	deadline := time.Now().Add(2 * time.Second)
	for _, ok := st.RulesBaseline("test"); !ok; _, ok = st.RulesBaseline("test") {
		if time.Now().After(deadline) {
			t.Fatal("no baseline taken")
		}
		time.Sleep(2 * time.Millisecond)
	}
	addNew(st, stub, newsletter("n1", 2))
	time.Sleep(50 * time.Millisecond)
	if len(stub.called()) != 0 {
		t.Fatalf("acted before the folders were known: %v", stub.called())
	}
	stub.mu.Lock()
	stub.all = []string{"INBOX", "Newsletters"}
	stub.mu.Unlock()
	folders, _ := stub.Folders(context.Background())
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: folders})
	stub.waitCall(t, "Move INBOX n1 Newsletters")
}

func (s *slowRules) FetchBody(context.Context, string, string) (*mail.Message, error) {
	return nil, errors.New("no content in this test")
}
