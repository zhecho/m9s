package view

import (
	"strings"
	"testing"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/ui"
)

func editorSkin(t *testing.T) *ui.Skin {
	t.Helper()
	skin, err := ui.LoadSkin("")
	if err != nil {
		t.Fatal(err)
	}
	return skin
}

func edRune(e *RuleEditor, r rune) {
	e.InputHandler()(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone), func(tview.Primitive) {})
}

func edKey(e *RuleEditor, k tcell.Key) {
	e.InputHandler()(tcell.NewEventKey(k, 0, tcell.ModNone), func(tview.Primitive) {})
}

func edType(e *RuleEditor, s string) {
	for _, r := range s {
		edRune(e, r)
	}
}

// edTo moves the cursor down to the n-th row of kind (0: the first).
func edTo(t *testing.T, e *RuleEditor, kind rowKind, n int) {
	t.Helper()
	for range 40 {
		if e.Row().Kind == kind {
			if n == 0 {
				return
			}
			n--
		}
		edRune(e, 'j')
	}
	t.Fatalf("no row %v", kind)
}

func TestRuleEditor_typesName(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(newRuleForm(), "new rule", true)
	changes := 0
	e.SetOnChange(func() { changes++ })
	edKey(e, tcell.KeyEnter)
	edType(e, "abc")
	edKey(e, tcell.KeyEnter)
	if e.Form().Name != "abc" || !e.Dirty() || changes == 0 {
		t.Fatalf("name %q dirty %v changes %d", e.Form().Name, e.Dirty(), changes)
	}
}

func TestRuleEditor_escWhileTypingRestores(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	r := config.Rule{Name: "news", When: []config.Condition{{Any: "x"}}, Move: "N"}
	e.Load(formOf(r), "news", true)
	cancelled := 0
	e.SetOnCancel(func() { cancelled++ })
	edKey(e, tcell.KeyEnter)
	edType(e, "zz")
	edKey(e, tcell.KeyEscape)
	if e.Form().Name != "news" || e.Dirty() || cancelled != 0 || !e.Editing() {
		t.Fatalf("name %q dirty %v cancelled %d", e.Form().Name, e.Dirty(), cancelled)
	}
}

func TestRuleEditor_backspaceEdits(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(formOf(config.Rule{Name: "news", When: []config.Condition{{Any: "x"}}, Move: "N"}), "news", true)
	edKey(e, tcell.KeyEnter)
	edKey(e, tcell.KeyBackspace2)
	edType(e, "t")
	edKey(e, tcell.KeyTab)
	if e.Form().Name != "newt" {
		t.Fatalf("name %q", e.Form().Name)
	}
}

func TestRuleEditor_escCancels(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(newRuleForm(), "new rule", true)
	cancelled := 0
	e.SetOnCancel(func() { cancelled++ })
	edKey(e, tcell.KeyEscape)
	edTo(t, e, rowCancel, 0)
	edKey(e, tcell.KeyEnter)
	if cancelled != 2 {
		t.Fatalf("cancelled %d", cancelled)
	}
}

func TestRuleEditor_pickRows(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(newRuleForm(), "new rule", true)
	var picked []formRow
	e.SetOnPick(func(r formRow) { picked = append(picked, r) })
	saved := 0
	e.SetOnSave(func() { saved++ })
	edTo(t, e, rowMatch, 0)
	edKey(e, tcell.KeyEnter)
	edTo(t, e, rowFolder, 0)
	edKey(e, tcell.KeyEnter)
	edTo(t, e, rowSave, 0)
	edKey(e, tcell.KeyEnter)
	if len(picked) != 2 || picked[0] != (formRow{rowMatch, 0}) || picked[1].Kind != rowFolder || saved != 1 {
		t.Fatalf("picked %+v saved %d", picked, saved)
	}
}

func TestRuleEditor_addAndRemoveCondition(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(newRuleForm(), "new rule", true)
	edTo(t, e, rowAddCond, 0)
	edKey(e, tcell.KeyEnter)
	if len(e.Form().Conds) != 2 {
		t.Fatalf("conds %d", len(e.Form().Conds))
	}
	edKey(e, tcell.KeyHome)
	edTo(t, e, rowMatch, 1)
	edRune(e, 'd')
	if len(e.Form().Conds) != 1 {
		t.Fatalf("conds %d after d", len(e.Form().Conds))
	}
	edKey(e, tcell.KeyHome)
	edTo(t, e, rowMatch, 0)
	edRune(e, 'd')
	if len(e.Form().Conds) != 1 {
		t.Fatal("removed the last condition")
	}
}

func TestRuleEditor_readOnlyIgnoresEdits(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(newRuleForm(), "new rule", false)
	edKey(e, tcell.KeyEnter)
	edType(e, "abc")
	if e.Dirty() || e.Form().Name != "" || e.Editing() {
		t.Fatal("read-only editor changed")
	}
}

func drawText(p tview.Primitive, w, h int) string {
	screen := tcell.NewSimulationScreen("UTF-8")
	_ = screen.Init()
	defer screen.Fini()
	screen.SetSize(w, h)
	p.SetRect(0, 0, w, h)
	p.Draw(screen)
	screen.Show()
	cells, sw, sh := screen.GetContents()
	var b strings.Builder
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			if r := cells[y*sw+x].Runes; len(r) > 0 {
				b.WriteRune(r[0])
			}
		}
		b.WriteRune('\n')
	}
	return b.String()
}

func TestRuleEditor_drawsRows(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	r := config.Rule{Name: "newsletters", When: []config.Condition{{Headers: []string{"From", "List-Id"}, Regex: `(?i)substack\.com`}}, Move: "Newsletters"}
	e.Load(formOf(r), "newsletters", true)
	e.SetTest("test on INBOX: 37 of 4,812 match", []string{"Weekly digest  news@substack.com"})
	out := drawText(e, 80, 22)
	for _, want := range []string{"Name", "newsletters", "From, List-Id", "── then ──", "Newsletters", "[ Save ]", "[ Cancel ]", "[ Test ]", "37 of 4,812 match", "Weekly digest"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestRuleEditor_drawsRegexError(t *testing.T) {
	e := NewRuleEditor(editorSkin(t))
	e.Load(formOf(config.Rule{Name: "a", When: []config.Condition{{Any: "("}}, Move: "N"}), "a", true)
	if out := drawText(e, 100, 20); !strings.Contains(out, "missing closing )") {
		t.Errorf("no regex error in\n%s", out)
	}
}

func TestRulesList_titleAndSelect(t *testing.T) {
	l := NewRulesList(editorSkin(t))
	if l.Selected() != -1 {
		t.Fatal("empty list has a selection")
	}
	rules := []config.Rule{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	l.SetRules("gmail", rules, map[string]bool{"b": true})
	if l.Title() != "Rules · gmail" || l.Selected() != 0 {
		t.Fatalf("title %q selected %d", l.Title(), l.Selected())
	}
	l.Select(2)
	if l.Selected() != 2 {
		t.Fatalf("selected %d", l.Selected())
	}
	if out := drawText(l, 30, 8); !strings.Contains(out, "a") || !strings.Contains(out, "Rules · gmail") {
		t.Fatalf("draw:\n%s", out)
	}
}
