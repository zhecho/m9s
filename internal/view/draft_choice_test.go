package view

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
	smtpadapter "github.com/zhecho/m9s/internal/mail/smtp"
	msync "github.com/zhecho/m9s/internal/sync"
)

// copyRecorder records the server draft copies m9s removes.
type copyRecorder struct {
	msync.Account
	mu  sync.Mutex
	ids []string
}

func (c *copyRecorder) DeleteDraftCopy(_ context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ids = append(c.ids, id)
	return nil
}

func (c *copyRecorder) removed() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.ids)
}

func TestSendModal_buttonsIncludeDiscard(t *testing.T) {
	ra, _ := draftsApp(t)
	ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Body: "b"}, acct: "test"})
	want := []string{"Send", "Server Draft", "Local Draft", "Discard"}
	if !slices.Equal(ra.testModalButtons, want) {
		t.Fatalf("buttons = %v, want %v", ra.testModalButtons, want)
	}
}

func TestSendModal_escAndDiscardKeepNothingNew(t *testing.T) {
	for _, label := range []string{"Discard", ""} {
		ra, ds := draftsApp(t)
		ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Subject: "Re: hi", Body: "> quoted"}, acct: "test"})
		ra.testModalDone(-1, label)
		if metas, _ := ds.List("test"); len(metas) != 1 {
			t.Fatalf("%q: drafts = %d, want only the seeded one", label, len(metas))
		}
	}
}

func TestSendModal_escKeepsExistingDraftAsItWas(t *testing.T) {
	ra, ds := draftsApp(t)
	metas, _ := ds.List("test")
	id := metas[0].ID
	ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Subject: "unsent reply", Body: "new"}, acct: "test", localID: id})
	ra.testModalDone(-1, "")
	if d, err := ds.Load("test", id); err != nil || d.Body != "x" {
		t.Fatalf("draft = %+v, %v; want the old body", d, err)
	}
}

func TestSendModal_escDoesNotRemoveServerCopy(t *testing.T) {
	var rec *copyRecorder
	ra, _ := draftsAppWith(t, func(eng msync.Account) msync.Account {
		rec = &copyRecorder{Account: eng}
		return rec
	})
	p := pendingDraft{draft: smtpadapter.Draft{Subject: "s", Body: "b"}, acct: "test", supersede: "S1"}
	ra.showSendModal(p)
	ra.testModalDone(-1, "")
	time.Sleep(50 * time.Millisecond)
	if got := rec.removed(); len(got) != 0 {
		t.Fatalf("esc removed the server copy: %v", got)
	}
	ra.showSendModal(p)
	ra.testModalDone(2, "Local Draft")
	deadline := time.Now().Add(2 * time.Second)
	for !slices.Equal(rec.removed(), []string{"S1"}) {
		if time.Now().After(deadline) {
			t.Fatalf("removed = %v, want [S1]", rec.removed())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSendModal_localDraftSavesNew(t *testing.T) {
	ra, ds := draftsApp(t)
	ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Subject: "new one", Body: "b"}, acct: "test"})
	ra.testModalDone(2, "Local Draft")
	metas, _ := ds.List("test")
	if len(metas) != 2 {
		t.Fatalf("drafts = %d, want 2", len(metas))
	}
	for _, m := range metas {
		if m.Subject == "new one" && !m.LocalOnly {
			t.Fatal("the new Local Draft is not local-only")
		}
	}
}

func TestSendModal_sendSavesFirst(t *testing.T) {
	ra, ds := draftsApp(t)
	var sentID string
	var stored bool
	ra.sendFn = func(d smtpadapter.Draft, id, acct string) {
		sentID = id
		_, err := ds.Load(acct, id)
		stored = err == nil && strings.Contains(d.Body, "b")
	}
	ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Subject: "go", Body: "b"}, acct: "test"})
	ra.testModalDone(0, "Send")
	if sentID == "" || !stored {
		t.Fatalf("sent id %q stored %v", sentID, stored)
	}
}

// While the question is open the text is held only in memory: Ctrl-C must
// not quit and lose it.
func TestSendModal_ctrlCDoesNotQuit(t *testing.T) {
	ra, _ := draftsApp(t)
	ra.showSendModal(pendingDraft{draft: smtpadapter.Draft{Body: "a long reply"}, acct: "test"})
	if ev := sendKey(ra, tcell.KeyCtrlC); ev != nil {
		t.Fatal("Ctrl-C with the question open reaches tview, which quits")
	}
	if got := ra.uiApp.StatusBar.FlashText(); got != "Choose Send, a draft or Discard first" {
		t.Fatalf("flash = %q", got)
	}
	if !ra.uiApp.Pages.HasPage("send-modal") {
		t.Fatal("the question went away")
	}
}
