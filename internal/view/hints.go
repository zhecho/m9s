package view

import "github.com/zhecho/m9s/internal/ui"

// paneKind identifies which of the three panes has focus.
type paneKind int

const (
	paneFolders paneKind = iota
	paneMailList
	panePreview
	paneLog
)

// generalHints are the keys that work from every pane. Labels of rebindable
// actions come from km; an unbound action yields an empty Key, which the
// header skips.
func generalHints(km ui.KeyMap) []ui.KeyHint {
	accounts := ""
	prev, next := km.KeyFor(ui.ActionSwitchAccountPrev), km.KeyFor(ui.ActionSwitchAccountNext)
	switch {
	case prev != "" && next != "":
		accounts = prev + " " + next
	case prev != "":
		accounts = prev
	default:
		accounts = next
	}
	return []ui.KeyHint{
		{Key: "j/k", Desc: "Navigate"},
		{Key: "g/G", Desc: "Top/Bottom"},
		{Key: "tab", Desc: "Next pane"},
		{Key: accounts, Desc: "Account"},
		{Key: km.KeyFor(ui.ActionCommandBar), Desc: "Command"},
		{Key: km.KeyFor(ui.ActionCompose), Desc: "Compose"},
		{Key: km.KeyFor(ui.ActionSync), Desc: "Sync"},
		{Key: km.KeyFor(ui.ActionLog), Desc: "Logs"},
		{Key: km.KeyFor(ui.ActionSearchLocal), Desc: "Filter"},
		{Key: km.KeyFor(ui.ActionHelp), Desc: "Help"},
		{Key: km.KeyFor(ui.ActionBack), Desc: "Quit"},
	}
}

// paneHints are the keys that only make sense in the focused pane. Only keys
// that actually do something there are listed.
// canEdit adds <e> Edit: on a local draft, or in the server's Drafts folder.
func paneHints(km ui.KeyMap, pane paneKind, canEdit bool) []ui.KeyHint {
	var hints []ui.KeyHint
	if pane == paneLog {
		return []ui.KeyHint{{Key: "esc", Desc: "Clear filter / leave"}} // j/k and / are among the general keys
	}
	if pane == paneFolders {
		hints = []ui.KeyHint{{Key: "enter", Desc: "Open"}}
		if canEdit { // a local draft
			return append(hints,
				ui.KeyHint{Key: km.KeyFor(ui.ActionEdit), Desc: "Edit"},
				ui.KeyHint{Key: km.KeyFor(ui.ActionDelete), Desc: "Delete"})
		}
		return append(hints,
			ui.KeyHint{Key: km.KeyFor(ui.ActionNewFolder), Desc: "New folder"},
			ui.KeyHint{Key: km.KeyFor(ui.ActionEdit), Desc: "Rename"},
			ui.KeyHint{Key: km.KeyFor(ui.ActionDelete), Desc: "Delete"},
			ui.KeyHint{Key: km.KeyFor(ui.ActionReply), Desc: "Rules"})
	}
	hints = []ui.KeyHint{
		{Key: km.KeyFor(ui.ActionReply), Desc: "Reply"},
		{Key: km.KeyFor(ui.ActionReplyAll), Desc: "Reply all"},
		{Key: km.KeyFor(ui.ActionDelete), Desc: "Delete"},
		{Key: km.KeyFor(ui.ActionMarkUnread), Desc: "Unread"},
		{Key: km.KeyFor(ui.ActionOpenBrowser), Desc: "Browser"},
		{Key: km.KeyFor(ui.ActionSaveAttachments), Desc: "Save"},
		{Key: km.KeyFor(ui.ActionOpenAttachment), Desc: "Open"},
	}
	if canEdit {
		// The header has room for one more: a local draft has no raw source.
		hints = append(hints, ui.KeyHint{Key: km.KeyFor(ui.ActionEdit), Desc: "Edit"})
	} else {
		hints = append(hints, ui.KeyHint{Key: km.KeyFor(ui.ActionRaw), Desc: "Raw"})
	}
	return hints
}

// promptHints replace all other hints while the : or / prompt is open.
func promptHints(command bool) []ui.KeyHint {
	hints := []ui.KeyHint{
		{Key: "enter", Desc: "Accept"},
		{Key: "esc", Desc: "Cancel"},
	}
	if command {
		hints = append(hints, ui.KeyHint{Key: "tab", Desc: "Complete"})
	}
	return hints
}

// rulesHints are the Rules screen's keys: the list's, or the editor's while
// a rule is edited.
func rulesHints(km ui.KeyMap, editing bool) []ui.KeyHint {
	if editing {
		return []ui.KeyHint{
			{Key: "enter", Desc: "Change"},
			{Key: km.KeyFor(ui.ActionDelete), Desc: "Remove condition"},
			{Key: "t", Desc: "Test"},
			{Key: km.KeyFor(ui.ActionHelp), Desc: "Help"},
			{Key: "esc", Desc: "Cancel"},
		}
	}
	move := km.KeyFor(ui.ActionScrollPreviewDown) + "/" + km.KeyFor(ui.ActionScrollPreviewUp)
	return []ui.KeyHint{
		{Key: km.KeyFor(ui.ActionNewFolder), Desc: "New"},
		{Key: km.KeyFor(ui.ActionEdit), Desc: "Edit"},
		{Key: km.KeyFor(ui.ActionDelete), Desc: "Delete"},
		{Key: move, Desc: "Move"},
		{Key: "t", Desc: "Test"},
		{Key: km.KeyFor(ui.ActionHelp), Desc: "Help"},
		{Key: km.KeyFor(ui.ActionBack), Desc: "Back"},
	}
}
