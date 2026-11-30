package view

import (
	"strings"
	"testing"
	"time"
)

// The state a dump shows names what held the keys in the freeze it was
// made for: a prompt left open with focus on a pane.
func TestDebugState_namesFocusPromptAndFilter(t *testing.T) {
	ra := promptApp(t)
	ra.startFilter()
	typeInPrompt(ra, "bob")
	got := ra.debugState()
	for _, want := range []string{
		"front page:    main",
		"focus:         prompt",
		`prompt:        open (/ filter or \ search)`,
		`filter:        "bob"`,
		"account:       test",
		"dialogs:       none",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("state lacks %q:\n%s", want, got)
		}
	}
	ra.uiApp.SetFocus(ra.maillist)
	if got := ra.debugState(); !strings.Contains(got, "focus:         mail list") || !strings.Contains(got, "prompt:        closed") {
		t.Errorf("after a click on the list:\n%s", got)
	}
}

// No event loop runs in a test, as none answers in a frozen m9s: the dump
// says so instead of waiting for ever.
func TestDebugState_blockedUISaysSo(t *testing.T) {
	ra := promptApp(t)
	got := ra.DebugState(50 * time.Millisecond)
	if !strings.Contains(got, "did not answer within 50ms") {
		t.Errorf("state = %q, want the UI reported as blocked", got)
	}
}
