package view

import (
	"fmt"
	"strings"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/ui"
)

// pageRaw is the full-screen raw source of a message (H).
const pageRaw = "raw"

// rawShown is how much of a message the raw page shows: tview lays out
// every line of its text on each draw, so a whole multi-MB attachment
// would stop the screen. The headers are always within it.
const rawShown = 1 << 20

// RawView shows a message exactly as received: every header, then the body
// as sent. Its text is never read for colour tags.
type RawView struct {
	*tview.TextView
	onClose func()
}

// NewRawView creates the raw page's view; q and esc call onClose.
func NewRawView(skin *ui.Skin, onClose func()) *RawView {
	tv := tview.NewTextView()
	tv.SetBorder(true)
	tv.SetTitleColor(skin.Color("accent"))
	tv.SetBorderColor(skin.Color("border"))
	tv.SetBackgroundColor(skin.Color("background"))
	tv.SetTextColor(skin.Color("foreground"))
	tv.SetDynamicColors(false) // a header may hold "[red]": shown as written
	tv.SetScrollable(true)
	tv.SetWrap(false) // ←/→ scroll long lines; wrapping a big message stalls every draw
	rv := &RawView{TextView: tv, onClose: onClose}
	tv.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape || (event.Key() == tcell.KeyRune && event.Rune() == 'q') {
			if rv.onClose != nil {
				rv.onClose()
			}
			return nil
		}
		return event
	})
	return rv
}

// rawText is raw as the screen shows it: line breaks as "\n" (mail uses
// CRLF; a stray CR would garble the line) and bytes that are not UTF-8
// (an 8bit windows-1251 header, say) as U+FFFD.
func rawText(raw []byte) string {
	s := strings.ToValidUTF8(string(raw), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// rawSize is a message size for the raw page's title: 56 B, 48 KB, 3.5 MB.
func rawSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", (n+512)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// openRaw handles H: the raw page of the message on screen, or, while its
// body loads, once it arrives. It reports false where H means nothing (the
// Folders pane, nothing selected), so the key goes on.
func (ra *RootApp) openRaw() bool {
	if ra.uiApp.GetFocus() == tview.Primitive(ra.folders) {
		return false
	}
	switch {
	case ra.currentMsg != nil && len(ra.currentMsg.Raw) > 0:
		ra.showRaw(ra.currentMsg)
	case ra.currentMsg != nil:
		ra.uiApp.StatusBar.Info("raw message not downloaded yet")
	case ra.selectedEnv != nil:
		ra.rawPending = ra.selectedEnv
		ra.uiApp.StatusBar.Info("Loading raw message…")
		ra.bodyLoader(ra.manager.Active(), ra.currentFolder, ra.selectedEnv, false)
	default:
		return false
	}
	return true
}

// showRaw opens the raw page on msg, remembering the page and pane to go
// back to.
func (ra *RootApp) showRaw(msg *mail.Message) {
	if page, _ := ra.uiApp.Pages.GetFrontPage(); page != pageRaw {
		ra.rawReturnPage, ra.rawReturnFocus = page, ra.uiApp.GetFocus()
	}
	subject := ""
	if msg.Envelope != nil {
		subject = msg.Envelope.Subject
	}
	ra.raw.SetTitle(fmt.Sprintf(" raw: %s (%s) ", subject, rawSize(len(msg.Raw))))
	text := rawText(msg.Raw)
	if len(msg.Raw) > rawShown {
		text = rawText(msg.Raw[:rawShown]) + fmt.Sprintf("\n… %s more not shown (the whole message is in the local copy)\n",
			rawSize(len(msg.Raw)-rawShown))
	}
	ra.raw.SetText(text)
	ra.raw.ScrollToBeginning()
	ra.uiApp.Pages.SwitchToPage(pageRaw)
	ra.uiApp.SetFocus(ra.raw)
}

// closeRaw goes back to the page and pane the raw page was opened from.
func (ra *RootApp) closeRaw() {
	page, focus := ra.rawReturnPage, ra.rawReturnFocus
	if page != pageMain && page != pageReader { // a dialog or a page that is gone
		page, focus = pageMain, ra.maillist
	}
	if focus == tview.Primitive(ra.prompt) { // the prompt left behind is closed
		focus = ra.maillist
	}
	ra.rawReturnPage, ra.rawReturnFocus = "", nil
	ra.uiApp.Pages.SwitchToPage(page)
	if focus == nil {
		focus = ra.maillist
	}
	ra.uiApp.SetFocus(focus)
}

// openPendingRaw opens the raw page of env if H was pressed while its body
// was loading. UI goroutine only.
func (ra *RootApp) openPendingRaw(env *mail.Envelope, msg *mail.Message) {
	if ra.rawPending != env || msg == nil {
		return
	}
	ra.rawPending = nil
	page, _ := ra.uiApp.Pages.GetFrontPage()
	if (page != pageMain && page != pageReader) || ra.overlayOpen() || ra.promptOpen {
		ra.uiApp.StatusBar.Info("Raw message ready: press H") // never over a dialog or the prompt
		return
	}
	if len(msg.Raw) == 0 {
		ra.uiApp.StatusBar.Info("raw message not downloaded yet")
		return
	}
	ra.showRaw(msg)
}
