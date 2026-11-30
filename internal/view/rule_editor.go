package view

import (
	"fmt"
	"slices"
	"strings"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/mattn/go-runewidth"
	"github.com/zhecho/m9s/internal/ui"
)

// RuleEditor shows one rule as rows on the Rules screen, and edits it:
// j/k move between rows, Enter changes the row (types into a text row,
// or asks for a pick), d on a condition removes it, Esc cancels. Read-only,
// it only shows the rule and scrolls with j/k.
type RuleEditor struct {
	*tview.Box
	skin *ui.Skin

	form, orig ruleForm
	editing    bool
	cursor     int // into form.Rows()
	offset     int // first line drawn

	typing bool
	text   []rune
	pos    int
	before string

	note       string
	empty      string // shown instead of a rule (an account without rules)
	testHeader string
	testLines  []string
	testStale  bool // the rule changed since the result shown

	onPick   func(formRow)
	onSave   func()
	onCancel func()
	onChange func()
	onRun    func()
}

// NewRuleEditor makes an empty editor.
func NewRuleEditor(skin *ui.Skin) *RuleEditor {
	e := &RuleEditor{Box: tview.NewBox(), skin: skin}
	e.SetBorder(true)
	e.SetTitleColor(skin.Color("header_fg"))
	e.SetBorderColor(skin.Color("border"))
	e.SetBackgroundColor(skin.Color("background"))
	return e
}

// Load shows f under title; editing false shows it read-only.
func (e *RuleEditor) Load(f ruleForm, title string, editing bool) {
	e.form, e.orig = f.clone(), f.clone()
	e.editing, e.cursor, e.offset, e.typing = editing, 0, 0, false
	e.note, e.empty = "", ""
	e.SetTitle(" " + tview.Escape(title) + " ")
}

// ShowText shows text instead of a rule, read-only.
func (e *RuleEditor) ShowText(text string) {
	e.Load(ruleForm{}, "Rules", false)
	e.empty = text
}

// Form is the rule as edited so far.
func (e *RuleEditor) Form() ruleForm { return e.form.clone() }

// SetForm replaces the rule being edited (after a pick), keeping the cursor.
func (e *RuleEditor) SetForm(f ruleForm) {
	e.form = f.clone()
	e.cursor = min(e.cursor, len(e.form.Rows())-1)
	e.changed()
}

// Dirty reports a change since Load.
func (e *RuleEditor) Dirty() bool { return !e.form.Equal(e.orig) }

// Editing reports whether the rule is being edited, not only shown.
func (e *RuleEditor) Editing() bool { return e.editing }

// Typing reports whether a text row is being typed into.
func (e *RuleEditor) Typing() bool { return e.typing }

// GoTo puts the cursor on the first row of kind.
func (e *RuleEditor) GoTo(kind rowKind) {
	if i := slices.IndexFunc(e.form.Rows(), func(r formRow) bool { return r.Kind == kind }); i >= 0 {
		e.cursor = i
	}
}

// Row is the row under the cursor.
func (e *RuleEditor) Row() formRow { return e.form.Rows()[e.cursor] }

// SetNote shows text (a save error, a switched-off rule) under the title.
func (e *RuleEditor) SetNote(text string) { e.note = text }

// SetTest shows the live test: its header row and the lines under it.
func (e *RuleEditor) SetTest(header string, lines []string) {
	e.testHeader, e.testLines, e.testStale = header, slices.Clone(lines), false
}

// SetTestStale marks the result shown as older than the rule.
func (e *RuleEditor) SetTestStale(stale bool) { e.testStale = stale }

// SetOnRun is called on Enter on [ Test ], or t.
func (e *RuleEditor) SetOnRun(fn func()) { e.onRun = fn }

// SetOnPick is called on Enter on a row that is chosen from a list.
func (e *RuleEditor) SetOnPick(fn func(formRow)) { e.onPick = fn }

// SetOnSave is called on Enter on Save.
func (e *RuleEditor) SetOnSave(fn func()) { e.onSave = fn }

// SetOnCancel is called on Esc, or Enter on Cancel.
func (e *RuleEditor) SetOnCancel(fn func()) { e.onCancel = fn }

// SetOnChange is called on every change of the rule.
func (e *RuleEditor) SetOnChange(fn func()) { e.onChange = fn }

func (e *RuleEditor) changed() {
	if e.onChange != nil {
		e.onChange()
	}
}

func call(fn func()) {
	if fn != nil {
		fn()
	}
}

// InputHandler handles the editor's keys.
func (e *RuleEditor) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return e.WrapInputHandler(func(ev *tcell.EventKey, _ func(tview.Primitive)) {
		switch {
		case !e.editing:
			e.scrollKey(ev)
		case e.typing:
			e.typeKey(ev)
		default:
			e.rowKey(ev)
		}
	})
}

// scrollKey moves the read-only view.
func (e *RuleEditor) scrollKey(ev *tcell.EventKey) {
	switch {
	case ev.Key() == tcell.KeyDown || ev.Key() == tcell.KeyRune && ev.Rune() == 'j':
		e.offset++
	case ev.Key() == tcell.KeyUp || ev.Key() == tcell.KeyRune && ev.Rune() == 'k':
		e.offset = max(e.offset-1, 0)
	}
}

func (e *RuleEditor) rowKey(ev *tcell.EventKey) {
	rows := e.form.Rows()
	r := rune(0)
	if ev.Key() == tcell.KeyRune {
		r = ev.Rune()
	}
	switch {
	case ev.Key() == tcell.KeyEscape:
		call(e.onCancel)
	case ev.Key() == tcell.KeyDown || r == 'j':
		e.cursor = min(e.cursor+1, len(rows)-1)
	case ev.Key() == tcell.KeyUp || r == 'k':
		e.cursor = max(e.cursor-1, 0)
	case ev.Key() == tcell.KeyHome || r == 'g':
		e.cursor = 0
	case ev.Key() == tcell.KeyEnd || r == 'G':
		e.cursor = len(rows) - 1
	case ev.Key() == tcell.KeyEnter:
		e.activate(rows[e.cursor])
	case r == 't':
		call(e.onRun)
	case r == 'd' && rows[e.cursor].Kind == rowMatch:
		if e.form.RemoveCond(rows[e.cursor].Cond) {
			e.cursor = min(e.cursor, len(e.form.Rows())-1)
			e.changed()
		}
	}
}

func (e *RuleEditor) activate(row formRow) {
	switch row.Kind {
	case rowName, rowRegex:
		e.before = e.fieldText(row)
		e.text, e.pos, e.typing = []rune(e.before), len([]rune(e.before)), true
	case rowAddCond:
		e.form.AddCond()
		e.changed()
	case rowSave:
		call(e.onSave)
	case rowCancel:
		call(e.onCancel)
	case rowRun:
		call(e.onRun)
	default:
		if e.onPick != nil {
			e.onPick(row)
		}
	}
}

func (e *RuleEditor) fieldText(row formRow) string {
	if row.Kind == rowName {
		return e.form.Name
	}
	return e.form.Conds[row.Cond].Regex
}

func (e *RuleEditor) setField(row formRow, s string) {
	if row.Kind == rowName {
		e.form.Name = s
	} else {
		e.form.Conds[row.Cond].Regex = s
	}
	e.changed()
}

func (e *RuleEditor) typeKey(ev *tcell.EventKey) {
	row := e.Row()
	edit := func() { e.setField(row, string(e.text)) }
	switch ev.Key() {
	case tcell.KeyEnter, tcell.KeyTab:
		e.typing = false
	case tcell.KeyEscape:
		e.typing = false
		if e.fieldText(row) != e.before {
			e.setField(row, e.before)
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if e.pos > 0 {
			e.text = slices.Delete(e.text, e.pos-1, e.pos)
			e.pos--
			edit()
		}
	case tcell.KeyDelete:
		if e.pos < len(e.text) {
			e.text = slices.Delete(e.text, e.pos, e.pos+1)
			edit()
		}
	case tcell.KeyLeft:
		e.pos = max(e.pos-1, 0)
	case tcell.KeyRight:
		e.pos = min(e.pos+1, len(e.text))
	case tcell.KeyCtrlU:
		e.text, e.pos = nil, 0
		edit()
	case tcell.KeyHome, tcell.KeyCtrlA:
		e.pos = 0
	case tcell.KeyEnd, tcell.KeyCtrlE:
		e.pos = len(e.text)
	case tcell.KeyRune:
		e.text = slices.Insert(e.text, e.pos, ev.Rune())
		e.pos++
		edit()
	}
}

// seg is part of a drawn line: text in a colour role, belonging to row
// (-1: to none).
type seg struct {
	text string
	role string
	row  int
}

const labelWidth = 11

func labelPad(s string) string { return fmt.Sprintf("%-*s", labelWidth, s) }

// lines are the editor's content, top to bottom.
func (e *RuleEditor) lines() [][]seg {
	var out [][]seg
	if e.note != "" {
		out = append(out, []seg{{e.note, "flash_err", -1}})
	}
	section := func(s string) { out = append(out, []seg{{"── " + s + " ──", "dim", -1}}) }
	picker := func(i int, label, value string) {
		out = append(out, []seg{{labelPad(label), "label", i}, {value + " ▾", "foreground", i}})
	}
	for i, row := range e.form.Rows() {
		switch row.Kind {
		case rowName:
			out = append(out, []seg{{labelPad("Name"), "label", i}, {e.form.Name, "foreground", i}})
		case rowMatch:
			if row.Cond == 0 {
				section("when (all must match)")
			}
			picker(i, fmt.Sprintf("%d Match", row.Cond+1), matchLabels[e.form.Conds[row.Cond].Kind])
		case rowHeaders:
			picker(i, "  Headers", strings.Join(e.form.Conds[row.Cond].Headers, ", "))
		case rowRegex:
			re := e.form.Conds[row.Cond].Regex
			line := []seg{{labelPad("  Regex"), "label", i}, {re, "foreground", i}}
			if msg := regexError(re); msg != "" {
				line = append(line, seg{"  ✗ " + msg, "flash_err", i})
			}
			out = append(out, line)
		case rowAddCond:
			out = append(out, []seg{{"  + add condition", "dim", i}})
		case rowAction:
			section("then")
			action := "Move"
			if e.form.Trash {
				action = "Trash"
			}
			picker(i, "Action", action)
		case rowFolder:
			folder := e.form.Folder
			if folder == "" {
				folder = "(pick a folder)"
			}
			picker(i, "Folder", folder)
		case rowSave:
			out = append(out, []seg{{"[ Save ]", "header_fg", i}})
		case rowCancel: // on the Save line
			last := len(out) - 1
			out[last] = append(out[last], seg{"  ", "foreground", -1}, seg{"[ Cancel ]", "header_fg", i})
		case rowRun: // on the Save line too
			last := len(out) - 1
			out[last] = append(out[last], seg{"  ", "foreground", -1}, seg{"[ Test ]", "header_fg", i})
		case rowTest:
			header := e.testHeader
			if header == "" {
				header = "test"
			}
			if e.testStale {
				header += " (rule changed — press t)"
			}
			out = append(out, []seg{{"── " + header + " ──", "dim", i}})
			for _, l := range e.testLines {
				out = append(out, []seg{{"  " + l, "foreground", -1}})
			}
		}
	}
	return out
}

// Draw draws the rows, the one under the cursor highlighted while editing.
func (e *RuleEditor) Draw(screen tcell.Screen) {
	e.DrawForSubclass(screen, e)
	x, y, w, h := e.GetInnerRect()
	if w <= 0 || h <= 0 {
		return
	}
	if e.empty != "" {
		tview.Print(screen, tview.Escape(e.empty), x+1, y, w-1, tview.AlignLeft, e.skin.Color("dim"))
		return
	}
	lines := e.lines()
	if e.editing {
		cur := 0
		for i, l := range lines {
			if slices.ContainsFunc(l, func(s seg) bool { return s.row == e.cursor }) {
				cur = i
				break
			}
		}
		if cur < e.offset {
			e.offset = cur
		}
		if cur >= e.offset+h {
			e.offset = cur - h + 1
		}
	}
	e.offset = max(min(e.offset, len(lines)-h), 0)
	for li := 0; li < h && e.offset+li < len(lines); li++ {
		col := x + 1
		for _, s := range lines[e.offset+li] {
			text, role, bg := s.text, s.role, "background"
			selected := e.editing && s.row == e.cursor
			if selected {
				role, bg = "selected_fg", "selected_bg"
			}
			if selected && e.typing && s.role == "foreground" {
				text = string(e.text)
				tx := col + runewidth.StringWidth(string(e.text[:e.pos]))
				if tx < x+w {
					screen.ShowCursor(tx, y+li)
				}
			}
			width := runewidth.StringWidth(text)
			for cx := col; cx < min(col+width, x+w); cx++ {
				screen.SetContent(cx, y+li, ' ', nil, e.skin.Style(role, bg))
			}
			tview.Print(screen, tview.Escape(text), col, y+li, x+w-col, tview.AlignLeft, e.skin.Color(role))
			col += width
			if col >= x+w {
				break
			}
		}
	}
}
