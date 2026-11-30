package view

import (
	"context"
	"slices"
	"testing"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	msync "github.com/zhecho/m9s/internal/sync"
)

// rulesStub is an account with folders that moves mail.
type rulesStub struct{ adminStub }

func (s *rulesStub) Move(_ context.Context, folder, id, dest string) error {
	s.record("Move " + folder + " " + id + " " + dest)
	return nil
}
func (s *rulesStub) Archive(context.Context, string, string) error { return nil }
func (s *rulesStub) MoveTargets(string) []string                   { return nil }

var _ msync.Mover = (*rulesStub)(nil)

func newsletterRule() config.Rule {
	return config.Rule{Name: "newsletters", When: []config.Condition{{Headers: []string{"From"}, Regex: "news@"}}, Move: "Newsletters"}
}

// rulesApp is adminApp on a rulesStub whose account has rules, with INBOX
// holding two newsletters and one other message.
func rulesApp(t *testing.T, rules ...config.Rule) (*RootApp, *rulesStub, chan func()) {
	t.Helper()
	stub := &rulesStub{adminStub{all: []string{"INBOX", "Newsletters", "All Mail"}}}
	ra, queued, st := adminAppOf(t, &stub.adminStub, stub)
	ra.manager.Active().Config.Rules = rules
	_ = st.AddMessages("test", "INBOX", []*mail.Envelope{
		{ID: "1", SortKey: 1, Subject: "a", From: []mail.Address{{Email: "news@x.io"}}},
		{ID: "2", SortKey: 2, Subject: "b", From: []mail.Address{{Email: "news@x.io"}}},
		{ID: "3", SortKey: 3, Subject: "c", From: []mail.Address{{Email: "bob@x.io"}}},
	})
	return ra, stub, queued
}

func TestRulesKey_rInFoldersPaneOpensPlan(t *testing.T) {
	ra, stub, queued := rulesApp(t, newsletterRule())
	ra.folders.SelectFolder("INBOX")
	sendRune(ra, 'r')
	runUntil(t, queued, "plan dialog", func() bool { return ra.uiApp.Pages.HasPage("delete-modal") })
	want := "Apply rules to INBOX (3 messages)?\n  newsletters → Newsletters  2"
	if ra.testDeleteModalText != want {
		t.Fatalf("dialog = %q, want %q", ra.testDeleteModalText, want)
	}
	if ra.testDeleteFocus != 1 {
		t.Fatal("dialog must start on Cancel")
	}
	ra.testDeleteModalDone(0, "Apply")
	runUntil(t, queued, "done flash", flashIs(ra, "Rules: 2 moved"))
	calls := stub.called()
	if !slices.Contains(calls, "Move INBOX 1 Newsletters") || !slices.Contains(calls, "Move INBOX 2 Newsletters") {
		t.Fatalf("calls = %v", calls)
	}
}

func TestRulesKey_rInMailListStillReplies(t *testing.T) {
	ra, _, _ := rulesApp(t, newsletterRule())
	ra.uiApp.SetFocus(ra.maillist)
	ra.setPane(paneMailList)
	sendRune(ra, 'r')
	if ra.uiApp.Pages.HasPage("delete-modal") || ra.uiApp.StatusBar.BusyText() == "checking rules…" {
		t.Fatal("r in the mail list ran the rules")
	}
}

func TestRulesCommand_runsOnOpenFolder(t *testing.T) {
	ra, _, queued := rulesApp(t, newsletterRule())
	ra.currentFolder = &mail.Folder{Name: "INBOX", Delimiter: "/"}
	ra.runCommand("rules", nil, nil)
	runUntil(t, queued, "plan dialog", func() bool { return ra.uiApp.Pages.HasPage("delete-modal") })
}

func TestRules_allMailRefused(t *testing.T) {
	ra, _, _ := rulesApp(t, newsletterRule())
	ra.folders.SelectFolder("All Mail")
	sendRune(ra, 'r')
	if got := ra.uiApp.StatusBar.FlashText(); got != "Rules can't run on All Mail" {
		t.Fatalf("flash = %q", got)
	}
}

func TestRules_noMatchFlash(t *testing.T) {
	ra, _, queued := rulesApp(t, config.Rule{Name: "x", When: []config.Condition{{Headers: []string{"Subject"}, Regex: "nothing"}}, Move: "Newsletters"})
	ra.folders.SelectFolder("INBOX")
	sendRune(ra, 'r')
	runUntil(t, queued, "no-match flash", flashIs(ra, "No rule matches in INBOX"))
}
