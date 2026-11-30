package view

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/mail"
	smtpadapter "github.com/zhecho/m9s/internal/mail/smtp"
	msync "github.com/zhecho/m9s/internal/sync"
)

// busyApp is a wired app whose busy cell shows a task at once.
func busyApp(t *testing.T) *RootApp {
	t.Helper()
	ra := newWiredRootApp(t, "test")
	ra.uiApp.StatusBar.SetBusyTiming(0, time.Millisecond)
	return ra
}

// waitBusy waits until the busy cell says want ("" = nothing running).
func waitBusy(t *testing.T, ra *RootApp, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for got := ra.uiApp.StatusBar.BusyText(); got != want; got = ra.uiApp.StatusBar.BusyText() {
		if time.Now().After(deadline) {
			t.Fatalf("busy = %q, want %q", got, want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// slowAccount answers a folder listing and a body only once released, and
// has a live listing of "All Mail" while live is open.
type slowAccount struct {
	stubAccount
	release chan struct{}
	bodyErr error
	live    chan struct{}
}

func (s *slowAccount) FetchHeaders(ctx context.Context, folder string, a, b int) ([]*mail.Envelope, error) {
	<-s.release
	return s.stubAccount.FetchHeaders(ctx, folder, a, b)
}

func (s *slowAccount) FetchBody(context.Context, string, string) (*mail.Message, error) {
	<-s.release
	return nil, s.bodyErr
}

func (s *slowAccount) Listing(folder string) <-chan struct{} {
	if folder != "All Mail" || s.live == nil {
		return nil
	}
	return s.live
}

var _ msync.LiveLister = (*slowAccount)(nil)

func TestBusy_searchShowsUntilTheAnswer(t *testing.T) {
	ra, stub := searchApp(t)
	ra.uiApp.StatusBar.SetBusyTiming(0, time.Millisecond)
	ra.startSearch("invoice", "")
	stub.waitCall(t, "Search INBOX invoice")
	if got := ra.uiApp.StatusBar.BusyText(); !strings.Contains(got, `searching`) {
		t.Fatalf("busy = %q, want the search until its answer is shown", got)
	}
	stub.runQueued(t)
	waitBusy(t, ra, "")
}

// A search still on its way shows in the busy cell, not as a passing flash.
func TestBusy_searchLabelWhileWaiting(t *testing.T) {
	stub := &pagedSearchStub{results: 120, total: 1240, estimate: true}
	ra := pagedSearchApp(t, "gmail", stub)
	ra.uiApp.StatusBar.SetBusyTiming(0, time.Millisecond)
	serverSearch(ra, "linkedin")
	waitBusy(t, ra, `searching Gmail for "linkedin"… (about 20–30 s)`)
	stub.waitCursor(t, "")
	stub.run(t)
	waitBusy(t, ra, "")
}

func TestBusy_openingFolderShowsUntilListed(t *testing.T) {
	ra := busyApp(t)
	stub := &slowAccount{release: make(chan struct{})}
	ra.engines["test"] = stub
	ra.onFolderSelected(&mail.Folder{Name: "INBOX"})
	waitBusy(t, ra, "opening INBOX…")
	close(stub.release)
	waitBusy(t, ra, "")
}

func TestBusy_allMailListingShows(t *testing.T) {
	ra := busyApp(t)
	stub := &slowAccount{release: make(chan struct{}), live: make(chan struct{})}
	close(stub.release)
	ra.engines["test"] = stub
	ra.onFolderSelected(&mail.Folder{Name: "All Mail"})
	waitBusy(t, ra, "listing All Mail…")
	close(stub.live)
	waitBusy(t, ra, "")
}

func TestBusy_failedLoadEnds(t *testing.T) {
	ra := busyApp(t)
	stub := &slowAccount{release: make(chan struct{}), bodyErr: errors.New("boom")}
	ra.engines["test"] = stub
	acct := ra.manager.Active()
	go ra.loadBody(acct, &mail.Folder{Name: "INBOX"}, &mail.Envelope{ID: "1"}, false, false, 0)
	waitBusy(t, ra, "loading message…")
	close(stub.release)
	waitBusy(t, ra, "")
}

func TestBusy_loadMoreSearchShows(t *testing.T) {
	stub := &pagedSearchStub{results: 120, total: 120, estimate: true}
	ra := pagedSearchApp(t, "gmail", stub)
	ra.uiApp.StatusBar.SetBusyTiming(0, time.Millisecond)
	serverSearch(ra, "linkedin")
	stub.waitCursor(t, "")
	stub.run(t)
	waitBusy(t, ra, "")
	ra.loadMoreSearch()
	waitBusy(t, ra, "loading more Gmail results… (about 20–30 s)")
	stub.waitCursor(t, "50")
	stub.run(t)
	waitBusy(t, ra, "")
}

// slowSender sends, and syncs, only once released; sending then fails.
type slowSender struct {
	slowAccount
	synced chan struct{}
}

func (s *slowSender) Send(context.Context, smtpadapter.Draft) ([]byte, error) {
	<-s.release
	return nil, errors.New("smtp down")
}

func (s *slowSender) SyncAll(context.Context) { <-s.synced }

func TestBusy_sendShowsUntilSent(t *testing.T) {
	ra := busyApp(t)
	stub := &slowSender{slowAccount: slowAccount{release: make(chan struct{})}}
	ra.engines["test"] = stub
	go ra.sendDraft(smtpadapter.Draft{To: []string{"a@x.io"}, Subject: "hi"}, "", "test")
	waitBusy(t, ra, "sending…")
	close(stub.release)
	waitBusy(t, ra, "")
}

func TestBusy_syncShowsUntilDone(t *testing.T) {
	ra := busyApp(t)
	stub := &slowSender{synced: make(chan struct{})}
	ra.engines["test"] = stub
	ra.syncAll()
	waitBusy(t, ra, "syncing…")
	close(stub.synced)
	waitBusy(t, ra, "")
}

// A single action shows until the server answers, also when it refuses.
func TestBusy_singleActionEndsOnError(t *testing.T) {
	ra := busyApp(t)
	release := make(chan struct{})
	ra.applyChange("archive", ra.manager.Active(), &stubAccount{}, &mail.Folder{Name: "INBOX"}, "Archived", true,
		func(context.Context) error {
			<-release
			return errors.New("refused")
		})
	waitBusy(t, ra, "archiving…")
	close(release)
	waitBusy(t, ra, "")
}

func TestBusy_doingOf(t *testing.T) {
	for done, want := range map[string]string{
		"Archived":       "archiving…",
		"Moved to Trash": "moving to Trash…",
		"Marked unread":  "marking unread…",
		"Starred":        "starring…",
		"Star removed":   "removing the star…",
		"Labels updated": "updating labels…",
		"Something else": "working…",
	} {
		if got := doingOf(done); got != want {
			t.Errorf("doingOf(%q) = %q, want %q", done, got, want)
		}
	}
}

// retryStub is an account whose connection failed; Retry is recorded.
type retryStub struct{ stubAccount }

func (s *retryStub) Retry() { s.record("Retry") }

// A reconnect asked with the sync key shows until the account connects or
// fails again.
func TestBusy_reconnectShowsUntilTheNextState(t *testing.T) {
	ra := busyApp(t)
	stub := &retryStub{}
	ra.engines["test"] = stub
	ra.handleStatus(msync.AccountStatus{AccountName: "test", State: msync.StateFailed, Attempt: 2, Err: errors.New("down")})
	ra.syncAll()
	stub.waitCall(t, "Retry")
	waitBusy(t, ra, "reconnecting…")
	ra.handleStatus(msync.AccountStatus{AccountName: "test", State: msync.StateConnecting})
	waitBusy(t, ra, "reconnecting…")
	ra.handleStatus(msync.AccountStatus{AccountName: "test", State: msync.StateConnected, Recovered: true})
	waitBusy(t, ra, "")
}
