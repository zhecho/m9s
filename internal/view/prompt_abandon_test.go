package view

import (
	"strings"
	"testing"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
)

// promptRowShown reports whether the prompt box is drawn on the main page.
func promptRowShown(ra *RootApp) bool {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		panic(err)
	}
	defer screen.Fini()
	screen.SetSize(120, 30)
	ra.uiApp.Pages.SetRect(0, 0, 120, 30)
	ra.uiApp.Pages.Draw(screen)
	screen.Show()
	cells, w, h := screen.GetContents()
	for y := range h {
		var b strings.Builder
		for x := range w {
			if r := cells[y*w+x].Runes; len(r) > 0 {
				b.WriteRune(r[0])
			}
		}
		line := b.String()
		if strings.Contains(line, "MAIL LIST") {
			continue // its title names a kept filter: "MAIL LIST: filter /bob"
		}
		if strings.Contains(line, " filter ") || strings.Contains(line, " command ") {
			return true
		}
	}
	return false
}

// A click on a pane while the / prompt is open moves focus there (tview's
// mouse handling): the prompt is left, its filter kept, and the global keys
// work again.
func TestPrompt_clickOnPaneLeavesFilterPrompt(t *testing.T) {
	ra := promptApp(t)
	ra.startFilter()
	typeInPrompt(ra, "bob")
	if !promptRowShown(ra) {
		t.Fatal("the open prompt is not drawn")
	}

	ra.uiApp.SetFocus(ra.maillist) // what a click on the list does

	if ra.promptOpen || promptRowShown(ra) {
		t.Fatalf("prompt still open after focus left it: open %v, row %v", ra.promptOpen, promptRowShown(ra))
	}
	if q := ra.maillist.FilterQuery(); q != "bob" {
		t.Errorf("filter = %q, want the typed bob kept", q)
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.maillist) {
		t.Error("focus must stay on the clicked pane")
	}
	if ev := sendRune(ra, 'l'); ev != nil {
		t.Error("l was not handled after the prompt was left")
	}
	if page, _ := ra.uiApp.Pages.GetFrontPage(); page != pageLog {
		t.Errorf("front page = %q, want log", page)
	}
}

// A : command left by a click is cancelled, not run.
func TestPrompt_clickOnPaneCancelsCommand(t *testing.T) {
	ra := promptApp(t)
	ra.startCommand()
	typeInPrompt(ra, "q")

	ra.uiApp.SetFocus(ra.folders)

	if ra.promptOpen || promptRowShown(ra) {
		t.Fatal("command prompt still open after focus left it")
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.folders) {
		t.Error("focus must stay on the clicked pane")
	}
}

// Focus can reach a primitive without a focus callback (the log pane, a
// pane inside another); the next key then finds the prompt left behind,
// closes it and is handled as usual.
func TestPrompt_keyAfterFocusLeftClosesPrompt(t *testing.T) {
	ra := promptApp(t)
	ra.startFilter()
	typeInPrompt(ra, "bob")
	ra.uiApp.SetFocus(tview.NewBox()) // somewhere with no focus callback

	if ev := sendRune(ra, 'l'); ev != nil {
		t.Error("l was not handled with focus outside the prompt")
	}
	if ra.promptOpen || promptRowShown(ra) {
		t.Error("prompt still open after a key outside it")
	}
}
