package view

import (
	"slices"
	"strings"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/ui"
)

// pageMovePicker is the page of the folder picker m opens.
const pageMovePicker = "move-picker"

// pageParentPicker is the page of the window n opens to choose where the
// new folder goes.
const pageParentPicker = "parent-picker"

// topLevel is the first item of the n window: the new folder has no parent.
const topLevel = "(top level)"

// FolderPicker is a centred list of folders, sorted by name: Enter picks the
// one under the cursor, Esc cancels.
type FolderPicker struct {
	*tview.Flex
	list   *tview.List
	items  []string
	choose func(string)
	cancel func()
}

// sortedFolders is folders sorted by name, ignoring case.
func sortedFolders(folders []string) []string {
	items := slices.Clone(folders)
	slices.SortFunc(items, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return items
}

// NewFolderPicker lists folders under title.
func NewFolderPicker(skin *ui.Skin, title string, folders []string, choose func(string), cancel func()) *FolderPicker {
	return newPicker(skin, title, sortedFolders(folders), choose, cancel)
}

// NewParentPicker is the n window: "(top level)" first, then folders
// sorted, the cursor on current when it is listed. choose gets "" for the
// top level.
func NewParentPicker(skin *ui.Skin, folders []string, current string, choose func(parent string), cancel func()) *FolderPicker {
	items := append([]string{topLevel}, sortedFolders(folders)...)
	p := newPicker(skin, "New folder in…", items, func(item string) {
		if item == topLevel {
			item = ""
		}
		choose(item)
	}, cancel)
	p.Select(current)
	return p
}

// newPicker lists items, in their order, under title.
func newPicker(skin *ui.Skin, title string, items []string, choose func(string), cancel func()) *FolderPicker {
	p := &FolderPicker{list: tview.NewList(), items: items, choose: choose, cancel: cancel}
	p.list.ShowSecondaryText(false)
	p.list.SetBackgroundColor(skin.Color("selected_bg"))
	p.list.SetMainTextColor(skin.Color("foreground"))
	p.list.SetSelectedBackgroundColor(skin.Color("accent"))
	p.list.SetSelectedTextColor(skin.Color("background"))
	p.list.SetBorder(true)
	p.list.SetBorderColor(skin.Color("accent"))
	p.list.SetTitle(" " + tview.Escape(title) + " ")
	width := len([]rune(title)) + 6
	for _, name := range items {
		width = max(width, len([]rune(name))+4)
		p.list.AddItem(tview.Escape(name), "", 0, nil)
	}
	height := min(len(items)+2, 20)
	p.Flex = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p.list, height, 0, true).
			AddItem(nil, 0, 1, false), min(width, 60), 0, true).
		AddItem(nil, 0, 1, false)
	return p
}

// Items are the folders in the order shown.
func (p *FolderPicker) Items() []string { return slices.Clone(p.items) }

// Current is the item under the cursor.
func (p *FolderPicker) Current() string {
	if i := p.list.GetCurrentItem(); i >= 0 && i < len(p.items) {
		return p.items[i]
	}
	return ""
}

// Select moves the cursor to item; false when it is not listed.
func (p *FolderPicker) Select(item string) bool {
	i := slices.Index(p.items, item)
	if i < 0 {
		return false
	}
	p.list.SetCurrentItem(i)
	return true
}

// Focus puts the keyboard on the list.
func (p *FolderPicker) Focus(delegate func(tview.Primitive)) { delegate(p.list) }

// HasFocus reports whether the list has focus.
func (p *FolderPicker) HasFocus() bool { return p.list.HasFocus() }

// InputHandler handles Enter and Esc, j/k (as down/up) and g/G (first and
// last), and leaves the rest of the movement to the list.
func (p *FolderPicker) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return func(ev *tcell.EventKey, setFocus func(tview.Primitive)) {
		if ev.Key() == tcell.KeyRune {
			switch ev.Rune() {
			case 'j':
				ev = tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
			case 'k':
				ev = tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
			case 'g':
				p.list.SetCurrentItem(0)
				return
			case 'G':
				p.list.SetCurrentItem(len(p.items) - 1)
				return
			}
		}
		switch ev.Key() {
		case tcell.KeyEscape:
			p.cancel()
		case tcell.KeyEnter:
			if i := p.list.GetCurrentItem(); i >= 0 && i < len(p.items) {
				p.choose(p.items[i])
			}
		default:
			if h := p.list.InputHandler(); h != nil {
				h(ev, setFocus)
			}
		}
	}
}
