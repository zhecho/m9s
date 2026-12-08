package view

import (
	"context"
	"strings"
	"testing"

	tcell "github.com/derailed/tcell/v2"

	"github.com/zhecho/m9s/internal/mail/graph/graphtest"
)

// readerShows reports whether the full-screen reader is in front and its
// text holds want.
func (h *flowHarness) readerShows(want string) bool {
	page, _ := h.ra.uiApp.Pages.GetFrontPage()
	return page == pageReader && strings.Contains(h.ra.reader.GetText(true), want)
}

// enterOnFirstRow focuses the mail list on its first row and presses enter.
func (h *flowHarness) enterOnFirstRow() {
	h.onUI(func() {
		h.ra.uiApp.SetFocus(h.ra.maillist)
		h.ra.maillist.Select(0, 0)
	})
	h.screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
}

// On IMAP, enter on a message opens it full screen; q goes back.
func TestReaderFlow_enterOpensIMAPMessage(t *testing.T) {
	h := newFlowHarness(t)
	msg := "From: a@example.com\r\nTo: b@example.com\r\nSubject: imap reader\r\n\r\nthe imap body\r\n"
	if _, err := h.server.Append(context.Background(), "INBOX", []byte(msg), nil); err != nil {
		t.Fatal(err)
	}
	h.eventually("INBOX listed", func() bool {
		return h.ra.currentFolder != nil && h.ra.currentFolder.Name == "INBOX" && h.ra.maillist.VisibleCount() == 1
	})
	h.enterOnFirstRow()
	h.eventually("reader shows the message", func() bool { return h.readerShows("the imap body") })
	h.key('q')
	h.eventually("back on the list", func() bool {
		page, _ := h.ra.uiApp.Pages.GetFrontPage()
		return page == pageMain && h.ra.mailListFocused()
	})
}

// On Outlook, enter on a message opens it full screen.
func TestReaderFlow_enterOpensOutlookMessage(t *testing.T) {
	h := newMicrosoftFlow(t, func(f *graphtest.Fake) {
		f.AddMessage(f.FolderID("inbox"), graphtest.Message{Subject: "outlook reader",
			Raw: []byte("From: a@example.com\r\nSubject: outlook reader\r\n\r\nthe outlook body\r\n")})
	})
	h.eventually("INBOX listed", func() bool { return h.ra.maillist.VisibleCount() == 1 && h.ra.selectedEnv != nil })
	h.enterOnFirstRow()
	h.eventually("reader shows the message", func() bool { return h.readerShows("the outlook body") })
}
