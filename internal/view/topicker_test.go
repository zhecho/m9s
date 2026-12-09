package view

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	"github.com/zhecho/m9s/internal/ui"
)

var someContacts = []store.Contact{ // newest first, as Store.Contacts lists them
	{Email: "zoe@corp.io", Name: "Zoe Annan"},
	{Email: "bob@annex.io", Name: "Bob"},
	{Email: "ann@x.io", Name: "Ann Lee"},
	{Email: "anna@y.io"},
	{Email: "carl@z.io", Name: "Doe, Carl"},
}

func emails(list []store.Contact) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.Email)
	}
	return out
}

func TestMatchContacts_prefixBeforeSubstringNewestFirst(t *testing.T) {
	got := emails(matchContacts(someContacts, "ann", 8))
	// zoe: a word of her name starts with ann; ann and anna: the email does;
	// bob: annex only contains it.
	want := []string{"zoe@corp.io", "ann@x.io", "anna@y.io", "bob@annex.io"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matches = %v, want %v", got, want)
	}
	if got := emails(matchContacts(someContacts, "ANN", 2)); !reflect.DeepEqual(got, want[:2]) {
		t.Errorf("limit 2, upper case = %v, want %v", got, want[:2])
	}
}

func TestMatchContacts_matchesNameAndLastPart(t *testing.T) {
	if got := emails(matchContacts(someContacts, "ann@x.io, lee", 8)); !reflect.DeepEqual(got, []string{}) {
		// lee is in Ann Lee's name, but she is already entered
		t.Errorf("matches = %v, want none", got)
	}
	if got := emails(matchContacts(someContacts, "bob@annex.io, Lee", 8)); !reflect.DeepEqual(got, []string{"ann@x.io"}) {
		t.Errorf("matches = %v, want ann (by name)", got)
	}
	if got := emails(matchContacts(someContacts, "", 3)); !reflect.DeepEqual(got, []string{"zoe@corp.io", "bob@annex.io", "ann@x.io"}) {
		t.Errorf("nothing typed = %v, want the newest three", got)
	}
	if got := matchContacts(someContacts, "nobody", 8); len(got) != 0 {
		t.Errorf("no match = %v", emails(got))
	}
}

func TestSplitRecipients_keepsQuotedCommas(t *testing.T) {
	got := splitRecipients(` a@x.io , "Doe, Carl" <carl@z.io>,, Bob <b@y.io>, `)
	want := []string{"a@x.io", `"Doe, Carl" <carl@z.io>`, "Bob <b@y.io>"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("split = %q, want %q", got, want)
	}
	if splitRecipients("") != nil || splitRecipients(" , ") != nil {
		t.Error("blank text has no recipients")
	}
}

func TestReplaceLastRecipient_quotesNamesWithCommas(t *testing.T) {
	carl := someContacts[4]
	if got := replaceLastRecipient("a@x.io, do", carl); got != `a@x.io, "Doe, Carl" <carl@z.io>` {
		t.Errorf("got %q", got)
	}
	if got := replaceLastRecipient("", someContacts[3]); got != "anna@y.io" {
		t.Errorf("got %q", got)
	}
}

// pickerKeys drives a ToPicker by hand and records what it gives.
type pickerRun struct {
	p    *ToPicker
	to   []string
	ok   bool
	done int
}

func newPickerRun(contacts []store.Contact) *pickerRun {
	skin, _ := ui.LoadSkin("")
	r := &pickerRun{}
	r.p = NewToPicker(skin, contacts, func(to []string, ok bool) { r.to, r.ok = to, ok; r.done++ })
	return r
}

func (r *pickerRun) keys(keys ...any) {
	for _, k := range keys {
		var ev *tcell.EventKey
		switch k := k.(type) {
		case string:
			for _, c := range k {
				r.p.InputHandler()(tcell.NewEventKey(tcell.KeyRune, c, tcell.ModNone), func(tview.Primitive) {})
			}
			continue
		case tcell.Key:
			ev = tcell.NewEventKey(k, 0, tcell.ModNone)
		}
		r.p.InputHandler()(ev, func(tview.Primitive) {})
	}
}

func TestToPicker_enterTakesTypedText(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("an", tcell.KeyEnter) // "an" matches ann@x.io, but nothing is highlighted
	if r.done != 1 || !r.ok || !reflect.DeepEqual(r.to, []string{"an"}) {
		t.Errorf("done %d ok %v to %q, want the typed text", r.done, r.ok, r.to)
	}
}

func TestToPicker_downThenEnterTakesMatch(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("ann", tcell.KeyDown, tcell.KeyDown)
	if r.p.Selected() != 1 {
		t.Fatalf("selected = %d, want 1", r.p.Selected())
	}
	r.keys(tcell.KeyUp, tcell.KeyCtrlN, tcell.KeyEnter)
	if !reflect.DeepEqual(r.to, []string{"Ann Lee <ann@x.io>"}) {
		t.Errorf("to = %q, want Ann Lee", r.to)
	}
}

func TestToPicker_upPastTheTopHighlightsNothing(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("ann", tcell.KeyDown, tcell.KeyUp, tcell.KeyUp)
	if r.p.Selected() != -1 {
		t.Errorf("selected = %d, want -1", r.p.Selected())
	}
	r.keys(tcell.KeyEnter)
	if !reflect.DeepEqual(r.to, []string{"ann"}) {
		t.Errorf("to = %q, want what was typed", r.to)
	}
}

func TestToPicker_tabAddsAndContinues(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("bo", tcell.KeyTab)
	if r.p.Text() != "Bob <bob@annex.io>, " || r.done != 0 {
		t.Fatalf("after tab: %q (done %d)", r.p.Text(), r.done)
	}
	if got := emails(r.p.Shown()); len(got) != 4 || got[0] != "zoe@corp.io" {
		t.Errorf("drop-down after tab = %v, want all but bob", got)
	}
	r.keys("do", tcell.KeyTab, "new@one.io", tcell.KeyEnter)
	want := []string{"Bob <bob@annex.io>", `"Doe, Carl" <carl@z.io>`, "new@one.io"}
	if !reflect.DeepEqual(r.to, want) {
		t.Errorf("to = %q, want %q", r.to, want)
	}
}

func TestToPicker_tabWithNoMatchKeepsText(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("qq@new.io", tcell.KeyTab)
	if r.p.Text() != "qq@new.io" {
		t.Errorf("text = %q", r.p.Text())
	}
}

func TestToPicker_escCancels(t *testing.T) {
	r := newPickerRun(someContacts)
	r.keys("ann", tcell.KeyDown, tcell.KeyEscape)
	if r.done != 1 || r.ok || r.to != nil {
		t.Errorf("done %d ok %v to %q, want cancelled", r.done, r.ok, r.to)
	}
}

func TestToPicker_noContacts(t *testing.T) {
	r := newPickerRun(nil)
	r.keys(tcell.KeyDown, tcell.KeyTab, "x@y.z", tcell.KeyEnter)
	if !reflect.DeepEqual(r.to, []string{"x@y.z"}) {
		t.Errorf("to = %q", r.to)
	}
}

// --- in the running app ---

func TestCompose_typedAddressReachesTheEditor(t *testing.T) {
	h := newFlowHarness(t)
	h.eventually("INBOX open", func() bool { return h.ra.currentFolder != nil })
	h.compose("new@one.io")
	h.eventually("send prompt", func() bool { return h.ra.uiApp.Pages.HasPage("send-modal") })
	if in := h.editorInput(0); !strings.Contains(in, "To: new@one.io\n") {
		t.Fatalf("editor input:\n%s", in)
	}
	h.onUI(func() { h.ra.testModalDone(3, "Discard") })
}

func TestCompose_pickedAddressReachesTheEditor(t *testing.T) {
	h := newFlowHarness(t)
	h.eventually("INBOX open", func() bool { return h.ra.currentFolder != nil })
	h.onUI(func() {
		_ = h.ra.store.PutEnvelopes("other", "INBOX", []*mail.Envelope{{ID: "9", SortKey: 9, Date: time.Now(),
			From: []mail.Address{{Name: "Ann Lee", Email: "Ann@X.io"}}}})
	})
	h.key('c')
	h.eventually("To: question", func() bool { return h.ra.uiApp.Pages.HasPage(pageToPicker) })
	for _, r := range "lee" {
		h.key(r)
	}
	h.press(tcell.KeyDown)
	h.press(tcell.KeyEnter)
	h.eventually("send prompt", func() bool { return h.ra.uiApp.Pages.HasPage("send-modal") })
	if in := h.editorInput(0); !strings.Contains(in, "To: Ann Lee <ann@x.io>\n") {
		t.Fatalf("editor input:\n%s", in)
	}
	h.onUI(func() { h.ra.testModalDone(3, "Discard") })
}

func TestCompose_escOpensNoEditor(t *testing.T) {
	h := newFlowHarness(t)
	h.eventually("INBOX open", func() bool { return h.ra.currentFolder != nil })
	h.onUI(func() { h.ra.uiApp.SetFocus(h.ra.maillist) })
	h.key('c')
	h.eventually("To: question", func() bool { return h.ra.uiApp.Pages.HasPage(pageToPicker) })
	h.key('q') // typed into the question: does not quit
	h.press(tcell.KeyEscape)
	h.eventually("question closed, focus back", func() bool {
		return !h.ra.uiApp.Pages.HasPage(pageToPicker) && h.ra.uiApp.GetFocus() == tview.Primitive(h.ra.maillist)
	})
	if _, err := os.Stat(h.capture + ".0"); err == nil {
		t.Error("the editor ran after Esc")
	}
}

func TestCompose_fromTheReader(t *testing.T) {
	h := newFlowHarness(t)
	h.eventually("INBOX open", func() bool { return h.ra.currentFolder != nil })
	h.onUI(func() { h.ra.uiApp.Pages.SwitchToPage(pageReader) })
	h.compose("r@x.io")
	h.eventually("send prompt", func() bool { return h.ra.uiApp.Pages.HasPage("send-modal") })
	if in := h.editorInput(0); !strings.Contains(in, "To: r@x.io\n") {
		t.Fatalf("editor input:\n%s", in)
	}
	h.onUI(func() { h.ra.testModalDone(3, "Discard") })
}
