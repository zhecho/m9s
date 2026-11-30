package view

import (
	"strings"

	"github.com/zhecho/m9s/internal/ui"
)

// task shows label in the bottom bar's busy cell until its Done: work the
// user started (a search, opening a folder, a delete…), never the
// background sync.
func (ra *RootApp) task(label string) *ui.Task { return ra.uiApp.StatusBar.Begin(label) }

// doingOf is the busy label of a change whose result applyChange says as
// done ("Archived" → "archiving…").
func doingOf(done string) string {
	switch {
	case done == "Archived":
		return "archiving…"
	case strings.HasPrefix(done, "Moved to "):
		return "moving to " + strings.TrimPrefix(done, "Moved to ") + "…"
	case done == "Marked unread":
		return "marking unread…"
	case done == "Starred":
		return "starring…"
	case done == "Star removed":
		return "removing the star…"
	case done == "Labels updated":
		return "updating labels…"
	}
	return "working…"
}
