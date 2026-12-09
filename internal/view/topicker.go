package view

import (
	"fmt"
	"strings"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	smtpadapter "github.com/zhecho/m9s/internal/mail/smtp"
	"github.com/zhecho/m9s/internal/store"
	"github.com/zhecho/m9s/internal/ui"
)

// pageToPicker is the To: question that c asks before the editor opens.
const pageToPicker = "to-picker"

// toPickerMatches is how many addresses the drop-down shows at most.
const toPickerMatches = 8

// ToPicker is a one-line To: prompt with a drop-down of the known addresses
// that match what is typed after the last comma. ↓/↑ (Ctrl-N/Ctrl-P) move
// a highlight through the drop-down; Tab takes the highlighted (or first)
// address and starts another; Enter takes the highlighted address, if any,
// and accepts; Esc cancels.
type ToPicker struct {
	*tview.Flex
	box    *tview.Flex
	prompt *ui.Prompt
	list   *tview.TextView
	skin   *ui.Skin
	all    []store.Contact
	shown  []store.Contact
	sel    int // index into shown; -1: nothing highlighted, Enter takes the text
	done   func(to []string, ok bool)
}

// NewToPicker asks for the recipients; done gets them, split at commas, or
// ok false on Esc.
func NewToPicker(skin *ui.Skin, contacts []store.Contact, done func(to []string, ok bool)) *ToPicker {
	p := &ToPicker{skin: skin, all: contacts, sel: -1, done: done}
	p.prompt = ui.NewPrompt(skin)
	p.list = tview.NewTextView()
	p.list.SetDynamicColors(true)
	p.list.SetWrap(false)
	p.list.SetBorder(true)
	p.list.SetBorderColor(skin.Color("accent"))
	p.list.SetBackgroundColor(skin.Color("selected_bg"))
	p.box = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(p.prompt, ui.PromptHeight, 0, true).
		AddItem(p.list, 0, 0, false).
		AddItem(nil, 0, 1, false)
	p.Flex = tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 2, 0, false).
			AddItem(p.box, 0, 1, true), 76, 0, true).
		AddItem(nil, 0, 1, false)
	p.prompt.Open(ui.PromptConfig{
		Label:    "To · tab adds · ↓↑ choose · enter edits the message",
		Prefix:   "To: ",
		OnChange: func(string) { p.refresh() },
		Keys:     p.key,
		OnDone: func(text string, accepted bool) {
			if !accepted {
				p.done(nil, false)
				return
			}
			if p.sel >= 0 {
				text = replaceLastRecipient(text, p.shown[p.sel])
			}
			p.done(splitRecipients(text), true)
		},
	})
	p.refresh()
	return p
}

// Text is what has been typed (for tests).
func (p *ToPicker) Text() string { return p.prompt.Text() }

// Shown are the addresses in the drop-down (for tests).
func (p *ToPicker) Shown() []store.Contact { return p.shown }

// Selected is the highlighted row, -1 for none (for tests).
func (p *ToPicker) Selected() int { return p.sel }

// Focus puts the keyboard on the prompt.
func (p *ToPicker) Focus(delegate func(tview.Primitive)) { delegate(p.prompt) }

// HasFocus reports whether the prompt has focus.
func (p *ToPicker) HasFocus() bool { return p.prompt.HasFocus() }

// InputHandler hands every key to the prompt.
func (p *ToPicker) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return p.prompt.InputHandler()
}

func (p *ToPicker) key(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyDown, tcell.KeyCtrlN:
		if p.sel < len(p.shown)-1 {
			p.sel++
			p.draw()
		}
		return true
	case tcell.KeyUp, tcell.KeyCtrlP:
		if p.sel >= 0 {
			p.sel-- // above the first row: back to what was typed
			p.draw()
		}
		return true
	case tcell.KeyTab:
		i := max(p.sel, 0)
		if i < len(p.shown) {
			p.prompt.SetInput(replaceLastRecipient(p.prompt.Text(), p.shown[i]) + ", ")
		}
		return true
	}
	return false
}

// refresh filters the drop-down after the text changed.
func (p *ToPicker) refresh() {
	text := p.prompt.Text()
	p.shown = matchContacts(p.all, text, toPickerMatches)
	p.sel = -1
	p.draw()
}

func (p *ToPicker) draw() {
	rows := 0
	if len(p.shown) > 0 {
		rows = len(p.shown) + 2
	}
	p.box.ResizeItem(p.list, rows, 0)
	var b strings.Builder
	for i, c := range p.shown {
		if i > 0 {
			b.WriteByte('\n')
		}
		line := " " + tview.Escape(c.String()) + " "
		if i == p.sel {
			fmt.Fprintf(&b, "[%s:%s]%s[-:-]", p.skin.ColorName("background"), p.skin.ColorName("accent"), line)
		} else {
			fmt.Fprintf(&b, "[%s::]%s[-::]", p.skin.ColorName("foreground"), line)
		}
	}
	p.list.SetText(b.String())
}

// matchContacts are up to limit addresses for the recipient being typed —
// the text after the last comma. Addresses whose email or name starts with
// it (or a word of the name does) come first, then those that contain it;
// each group keeps the list's order, most recently seen first. An address
// already entered before the last comma is left out.
func matchContacts(list []store.Contact, text string, limit int) []store.Contact {
	parts := splitRaw(text)
	q := ""
	if len(parts) > 0 {
		q = strings.ToLower(strings.TrimSpace(parts[len(parts)-1]))
	}
	entered := map[string]bool{}
	for _, part := range parts[:max(len(parts)-1, 0)] {
		entered[strings.ToLower(emailOf(part))] = true
	}
	var prefix, inside []store.Contact
	for _, c := range list {
		if entered[c.Email] {
			continue
		}
		name := strings.ToLower(c.Name)
		switch {
		case q == "", strings.HasPrefix(c.Email, q), strings.HasPrefix(name, q), strings.Contains(name, " "+q):
			prefix = append(prefix, c)
		case strings.Contains(c.Email, q), strings.Contains(name, q):
			inside = append(inside, c)
		}
		if len(prefix) >= limit {
			break
		}
	}
	out := append(prefix, inside...)
	return out[:min(len(out), limit)]
}

// replaceLastRecipient puts c in place of the recipient being typed.
func replaceLastRecipient(text string, c store.Contact) string {
	parts := splitRaw(text)
	if len(parts) == 0 {
		return recipientOf(c)
	}
	keep := make([]string, 0, len(parts))
	for _, part := range parts[:len(parts)-1] {
		if part = strings.TrimSpace(part); part != "" {
			keep = append(keep, part)
		}
	}
	return strings.Join(append(keep, recipientOf(c)), ", ")
}

// recipientOf is c as a To: entry; a name with a comma or other special
// character is quoted so the entry stays one address.
func recipientOf(c store.Contact) string {
	if c.Name == "" {
		return c.Email
	}
	if strings.ContainsAny(c.Name, `,;:"<>@()[]\`) {
		return fmt.Sprintf(`"%s" <%s>`, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(c.Name), c.Email)
	}
	return c.String()
}

// splitRecipients are the addresses typed, split at commas outside quotes
// and angle brackets, without blanks.
func splitRecipients(text string) []string {
	var out []string
	for _, part := range splitRaw(text) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// splitRaw splits text at commas outside quotes and angle brackets, keeping
// blank parts: the last one is what is being typed.
func splitRaw(text string) []string {
	if text == "" {
		return nil
	}
	var parts []string
	var cur strings.Builder
	quoted, angle, escaped := false, false, false
	for _, r := range text {
		switch {
		case escaped:
			escaped = false
		case quoted && r == '\\':
			escaped = true
		case r == '"' && !angle:
			quoted = !quoted
		case r == '<' && !quoted:
			angle = true
		case r == '>' && !quoted:
			angle = false
		case r == ',' && !quoted && !angle:
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteRune(r)
	}
	return append(parts, cur.String())
}

// emailOf is the address in "Name <email>", or the text itself.
func emailOf(entry string) string {
	entry = strings.TrimSpace(entry)
	if i, j := strings.LastIndexByte(entry, '<'), strings.LastIndexByte(entry, '>'); i >= 0 && j > i {
		return strings.TrimSpace(entry[i+1 : j])
	}
	return entry
}

// startCompose handles c: it asks for the recipients, then opens the editor
// on a new message to them. Esc asks nothing more.
func (ra *RootApp) startCompose() {
	if ra.uiApp.Pages.HasPage(pageToPicker) {
		return
	}
	previous := ra.uiApp.GetFocus()
	picker := NewToPicker(ra.uiApp.Skin, ra.store.Contacts(), func(to []string, ok bool) {
		ra.uiApp.Pages.RemovePage(pageToPicker)
		if previous != nil {
			ra.uiApp.SetFocus(previous)
		}
		if ok {
			ra.launchEditor(smtpadapter.Draft{From: ra.selfAddress(), To: to})
		}
	})
	ra.uiApp.Pages.AddPage(pageToPicker, picker, true, true)
	ra.uiApp.SetFocus(picker)
}

// selfAddresses are every account's own address.
func (ra *RootApp) selfAddresses() []string {
	var out []string
	for _, acct := range ra.manager.All() {
		if a := selfAddressOf(acct); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// rebuildContacts makes the To: address list again from the local mail.
func (ra *RootApp) rebuildContacts() {
	if err := ra.store.RebuildContacts(); err != nil {
		ui.AppLog.Warn("address list: %v", err)
	}
}
