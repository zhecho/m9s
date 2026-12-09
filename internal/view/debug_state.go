package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/derailed/tview"
)

// DebugState is what the screen shows and holds, for a debug dump (m9s
// dump): the front page, the focus, an open prompt or dialog, the open
// account, folder and filter. It asks the UI goroutine and waits at most
// timeout; a UI that does not answer is itself the finding.
func (ra *RootApp) DebugState(timeout time.Duration) string {
	out := make(chan string, 1)
	go ra.uiApp.QueueUpdate(func() { out <- ra.debugState() })
	select {
	case s := <-out:
		return s
	case <-time.After(timeout):
		return fmt.Sprintf("the UI goroutine did not answer within %s: it is blocked (its stack is below)\n", timeout)
	}
}

// debugState is DebugState's text. UI goroutine only.
func (ra *RootApp) debugState() string {
	var b strings.Builder
	line := func(key, format string, args ...any) {
		fmt.Fprintf(&b, "%-14s %s\n", key+":", fmt.Sprintf(format, args...))
	}
	front, _ := ra.uiApp.Pages.GetFrontPage()
	line("front page", "%s", front)
	var dialogs []string
	for _, p := range []string{"send-modal", "delete-modal", "label-picker", pageMovePicker, pageParentPicker, pageAttachPicker, pageAttachDir, pageToPicker} {
		if ra.uiApp.Pages.HasPage(p) {
			dialogs = append(dialogs, p)
		}
	}
	line("dialogs", "%s", orNone(strings.Join(dialogs, ", ")))
	line("focus", "%s", ra.focusName())
	prompt := "closed"
	if ra.promptOpen {
		kind := `/ filter or \ search`
		if ra.promptCommand {
			kind = ": command"
		}
		prompt = "open (" + kind + ")"
	}
	line("prompt", "%s", prompt)
	account := ""
	if acct := ra.manager.Active(); acct != nil {
		account = acct.Name
	}
	line("account", "%s", orNone(account))
	folder := ""
	if ra.currentFolder != nil {
		folder = ra.currentFolder.Name
	}
	line("folder", "%s", orNone(folder))
	line("filter", "%q", ra.maillist.FilterQuery())
	line("rows", "%d shown, %d marked", ra.maillist.VisibleCount(), len(ra.maillist.Marked()))
	line("server search", "results shown %v, one on its way %v", ra.search != nil, ra.searching)
	line("bulk action", "%v", ra.bulkBusy)
	line("reloading", "%v", ra.reloading)
	return b.String()
}

// focusName names the focused primitive: a pane, the prompt, or its type.
func (ra *RootApp) focusName() string {
	f := ra.uiApp.GetFocus()
	named := []struct {
		p    tview.Primitive
		name string
	}{
		{ra.folders, "folders"}, {ra.maillist, "mail list"}, {ra.preview, "preview"},
		{ra.prompt, "prompt"}, {ra.reader, "reader"}, {ra.logView, "log page"}, {ra.logPane, "log pane"},
	}
	if f == nil {
		return "none"
	}
	for _, n := range named {
		if n.p == f {
			return n.name
		}
	}
	return fmt.Sprintf("%T", f)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
