package view

import (
	"github.com/derailed/tcell/v2"
)

// handleKey is the help window's keys: the / search's (textSearch: / as
// you type, n and N, esc clears a search), then esc and q close. While a
// search is typed every letter, q included, goes into it.
func (hv *HelpView) handleKey(event *tcell.EventKey) *tcell.EventKey {
	if hv.textSearch.handleKey(event) {
		return nil
	}
	if event.Key() == tcell.KeyEscape || (event.Key() == tcell.KeyRune && event.Rune() == 'q') {
		if hv.onClose != nil {
			hv.onClose()
		}
		return nil
	}
	return event
}
