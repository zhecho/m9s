package view

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/mail"
)

const vivacomRaw = "From: VIVACOM <noreply@vivacom.bg>\r\nSubject: VIVACOM e-Faktura\r\n\r\nbody\r\n"

// rawApp is promptApp with INBOX open and env selected, its body msg
// (nil: still loading).
func rawApp(t *testing.T, raw string) (*RootApp, *mail.Envelope) {
	t.Helper()
	ra := promptApp(t)
	ra.currentFolder = &mail.Folder{Name: "INBOX", Delimiter: "/"}
	env := &mail.Envelope{ID: "9", Subject: "VIVACOM e-Faktura"}
	ra.selectedEnv = env
	if raw != "" {
		ra.currentMsg = mail.ParseMessage(env, []byte(raw))
	}
	ra.uiApp.SetFocus(ra.maillist)
	ra.setPane(paneMailList)
	return ra, env
}

func rawKey(ra *RootApp, ev *tcell.EventKey) {
	ra.raw.InputHandler()(ev, func(tview.Primitive) {})
}

func TestRaw_HOpensRawPage(t *testing.T) {
	ra, _ := rawApp(t, vivacomRaw)
	if ev := sendRune(ra, 'H'); ev != nil {
		t.Fatal("H was not consumed")
	}
	if page := frontPage(ra); page != pageRaw {
		t.Fatalf("front page = %q, want raw", page)
	}
	if text := ra.raw.text.GetText(true); !strings.Contains(text, "Subject: VIVACOM e-Faktura\n\nbody") {
		t.Errorf("text = %q", text)
	}
	if want := fmt.Sprintf(" raw: VIVACOM e-Faktura (%d B) ", len(vivacomRaw)); ra.raw.GetTitle() != want {
		t.Errorf("title = %q, want %q", ra.raw.GetTitle(), want)
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.raw.text) {
		t.Error("the raw page's text must take focus")
	}
}

func TestRaw_qReturnsWhereItWasOpened(t *testing.T) {
	ra, _ := rawApp(t, vivacomRaw)
	sendRune(ra, 'H')
	rawKey(ra, tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
	if page := frontPage(ra); page != pageMain || ra.uiApp.GetFocus() != tview.Primitive(ra.maillist) {
		t.Errorf("after q: page %q, focus %T; want main, mail list", page, ra.uiApp.GetFocus())
	}

	ra.uiApp.Pages.SwitchToPage(pageReader)
	ra.uiApp.SetFocus(ra.reader)
	sendRune(ra, 'H')
	if page := frontPage(ra); page != pageRaw {
		t.Fatalf("H in the reader: page %q, want raw", page)
	}
	rawKey(ra, tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	if page := frontPage(ra); page != pageReader || ra.uiApp.GetFocus() != tview.Primitive(ra.reader) {
		t.Errorf("after esc: page %q; want reader with focus", page)
	}
}

func TestRaw_showsTextLiterally(t *testing.T) {
	ra, _ := rawApp(t, "X-Tag: [red]alert[-] [::b]x [\"id\"]\r\n\r\nb\r\n")
	sendRune(ra, 'H')
	if rows := strings.Join(drawRaw(t, ra, 120, 10), "\n"); !strings.Contains(rows, `X-Tag: [red]alert[-] [::b]x ["id"]`) {
		t.Errorf("screen:\n%s", rows)
	}
}

func TestRaw_crlfShownAsLines(t *testing.T) {
	ra, _ := rawApp(t, "A: 1\r\nB: 2\r\n\r\nx\ry\r\n")
	sendRune(ra, 'H')
	if text := ra.raw.text.GetText(true); strings.Contains(text, "\r") || !strings.Contains(text, "A: 1\nB: 2\n\nx\ny") {
		t.Errorf("text = %q", text)
	}
}

func TestRaw_invalidUTF8Replaced(t *testing.T) {
	ra, _ := rawApp(t, "Subject: \xC8\xE2\r\n\r\nb\r\n") // windows-1251 "Ив", sent as 8bit
	sendRune(ra, 'H')
	if text := ra.raw.text.GetText(true); !strings.Contains(text, "�") {
		t.Errorf("text = %q, want the bad bytes as U+FFFD", text)
	}
}

func TestRaw_rawSize(t *testing.T) {
	for n, want := range map[int]string{56: "56 B", 49152: "48 KB", 3*1024*1024 + 512*1024: "3.5 MB"} {
		if got := rawSize(n); got != want {
			t.Errorf("rawSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestRaw_notDownloaded(t *testing.T) {
	ra, env := rawApp(t, "")
	ra.currentMsg = &mail.Message{Envelope: env} // an offline conversation's placeholder
	sendRune(ra, 'H')
	if got := ra.uiApp.StatusBar.FlashText(); got != "raw message not downloaded yet" {
		t.Errorf("flash = %q", got)
	}
	if page := frontPage(ra); page != pageMain {
		t.Errorf("front page = %q, want main", page)
	}
}

func TestRaw_pendingOpensOnArrival(t *testing.T) {
	ra, env := rawApp(t, "")
	loads := 0
	ra.bodyLoader = func(*mail.Account, *mail.Folder, *mail.Envelope, bool) { loads++ }
	sendRune(ra, 'H')
	if loads != 1 || ra.uiApp.StatusBar.FlashText() != "Loading raw message…" {
		t.Fatalf("loads %d, flash %q", loads, ra.uiApp.StatusBar.FlashText())
	}
	ra.bodyArrived(ra.manager.Active(), ra.currentFolder, env, mail.ParseMessage(env, []byte(vivacomRaw)))
	if page := frontPage(ra); page != pageRaw {
		t.Errorf("front page = %q, want raw once the body arrived", page)
	}
}

func TestRaw_pendingDroppedWhenSelectionMoves(t *testing.T) {
	ra, env := rawApp(t, "")
	ra.bodyLoader = func(*mail.Account, *mail.Folder, *mail.Envelope, bool) {}
	sendRune(ra, 'H')
	ra.selectedEnv = &mail.Envelope{ID: "10"}
	ra.bodyArrived(ra.manager.Active(), ra.currentFolder, env, mail.ParseMessage(env, []byte(vivacomRaw)))
	if page := frontPage(ra); page != pageMain {
		t.Errorf("front page = %q: the old message's raw page opened", page)
	}
	ra.onEnvelopeSelected(peopleEnvelopes()[0])
	if ra.rawPending != nil {
		t.Error("a new selection must drop the pending raw page")
	}
}

func TestRaw_globalKeysInertOnRawPage(t *testing.T) {
	ra, _ := rawApp(t, vivacomRaw)
	sendRune(ra, 'H')
	for _, r := range []rune{'H', 'l', 'q'} {
		if ev := sendRune(ra, r); ev == nil {
			t.Errorf("%q was taken by the global keys on the raw page", r)
		}
	}
	if page := frontPage(ra); page != pageRaw {
		t.Errorf("front page = %q, want raw", page)
	}
}

func TestRaw_HInFoldersPaneDoesNothing(t *testing.T) {
	ra, _ := rawApp(t, vivacomRaw)
	ra.uiApp.SetFocus(ra.folders)
	ra.setPane(paneFolders)
	if ev := sendRune(ra, 'H'); ev == nil {
		t.Error("H was consumed in the Folders pane")
	}
	if page := frontPage(ra); page != pageMain {
		t.Errorf("front page = %q, want main", page)
	}
}

// drawRaw draws the raw page on a w×h screen and returns its rows.
func drawRaw(t *testing.T, ra *RootApp, w, h int) []string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(w, h)
	ra.raw.SetRect(0, 0, w, h)
	ra.raw.Draw(screen)
	screen.Show()
	cells, cw, ch := screen.GetContents()
	rows := make([]string, ch)
	for y := range ch {
		var b strings.Builder
		for x := range cw {
			if r := cells[y*cw+x].Runes; len(r) > 0 {
				b.WriteRune(r[0])
			}
		}
		rows[y] = b.String()
	}
	return rows
}

// A message of several MB (a PDF invoice) opens at once: lines are not
// wrapped and only the first MiB is shown, with a line saying so.
func TestRaw_bigMessageOpensFast(t *testing.T) {
	line := strings.Repeat("QUJD", 19) + "\r\n" // 76 base64 characters
	raw := "Subject: big\r\nContent-Transfer-Encoding: base64\r\n\r\n" + strings.Repeat(line, 5*1024*1024/len(line))
	ra, _ := rawApp(t, raw)
	start := time.Now()
	sendRune(ra, 'H')
	drawRaw(t, ra, 120, 40)
	if d := time.Since(start); d > 2*time.Second && !raceEnabled {
		t.Fatalf("opening a %d-byte message took %s", len(raw), d)
	}
	text := ra.raw.text.GetText(true)
	if len(text) > rawShown+200 {
		t.Errorf("shown %d bytes, want at most about %d", len(text), rawShown)
	}
	if !strings.Contains(text, "MB more not shown (the whole message is in the local copy)") {
		t.Errorf("text ends %q, want the not-shown line", text[len(text)-120:])
	}
}

// A subject with tag syntax shows literally in the title too.
func TestRaw_titleShownLiterally(t *testing.T) {
	ra, env := rawApp(t, vivacomRaw)
	env.Subject = `[red]URGENT ["x"]`
	sendRune(ra, 'H')
	if rows := drawRaw(t, ra, 120, 10); !strings.Contains(rows[0], `raw: [red]URGENT ["x"]`) {
		t.Errorf("title row = %q", rows[0])
	}
}

// A body arriving while a dialog is open does not cover it: the raw page
// waits for H again.
func TestRaw_pendingNotOverADialog(t *testing.T) {
	ra, env := rawApp(t, "")
	ra.bodyLoader = func(*mail.Account, *mail.Folder, *mail.Envelope, bool) {}
	sendRune(ra, 'H')
	ra.showDeleteDialog("Delete?", nil, 0, func(string) {})
	ra.bodyArrived(ra.manager.Active(), ra.currentFolder, env, mail.ParseMessage(env, []byte(vivacomRaw)))
	if page := frontPage(ra); page != "delete-modal" {
		t.Errorf("front page = %q, want the dialog still in front", page)
	}
	if got := ra.uiApp.StatusBar.FlashText(); got != "Raw message ready: press H" {
		t.Errorf("flash = %q", got)
	}
}

// Closing the raw page never lands on a page that is gone or is not a full
// page: it falls back to the main page.
func TestRaw_closeFallsBackToMain(t *testing.T) {
	ra, _ := rawApp(t, vivacomRaw)
	sendRune(ra, 'H')
	ra.rawReturnPage, ra.rawReturnFocus = "delete-modal", ra.prompt
	ra.closeRaw()
	if page := frontPage(ra); page != pageMain || ra.uiApp.GetFocus() != tview.Primitive(ra.maillist) {
		t.Errorf("page %q, focus %T; want main, mail list", page, ra.uiApp.GetFocus())
	}
}

// A failed load drops the pending raw page: a later load (s, o, b) must not
// open it unasked.
func TestRaw_pendingDroppedOnFailure(t *testing.T) {
	ra, env := rawApp(t, "")
	ra.bodyLoader = func(*mail.Account, *mail.Folder, *mail.Envelope, bool) {}
	sendRune(ra, 'H')
	ra.bodyFailed(ra.manager.Active(), env, errors.New("offline"))
	if ra.rawPending != nil {
		t.Fatal("rawPending kept after the load failed")
	}
	ra.bodyArrived(ra.manager.Active(), ra.currentFolder, env, mail.ParseMessage(env, []byte(vivacomRaw)))
	if page := frontPage(ra); page != pageMain {
		t.Errorf("front page = %q: the raw page opened unasked", page)
	}
}

// A last row ending in an open "[" (no final line break) is shown whole:
// tview holds back such a tail as the start of a colour tag.
func TestRaw_lastRowEndingInOpenBracketShown(t *testing.T) {
	ra, _ := rawApp(t, "A: 1\r\n\r\nsee [abc")
	sendRune(ra, 'H')
	if rows := strings.Join(drawRaw(t, ra, 120, 10), "\n"); !strings.Contains(rows, "see [abc") {
		t.Errorf("screen:\n%s", rows)
	}
}
