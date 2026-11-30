package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/rules"
)

func TestTestLines_text(t *testing.T) {
	res := rules.TestResult{Units: 4812, Matches: 37, Earlier: map[string]int{"invoices": 3}, EarlierOrder: []string{"invoices"}, NotChecked: 2,
		First: []*mail.Envelope{{Subject: "Weekly digest", From: []mail.Address{{Email: "news@substack.com"}}}, {}}}
	header, lines := testLines(res, "INBOX")
	if header != "test on INBOX: 37 of 4,812 match" {
		t.Fatalf("header = %q", header)
	}
	want := []string{
		"Weekly digest  news@substack.com",
		"(no subject)  ",
		"… 3 taken by an earlier rule (invoices)",
		"… 2 not checked: content not downloaded yet",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("lines = %q", lines)
	}
	_, lines = testLines(rules.TestResult{Units: 1, Matches: 1, AlreadyThere: 1}, "Newsletters")
	if !slices.Contains(lines, "… 1 already in Newsletters") {
		t.Fatalf("lines = %q", lines)
	}
}

// testScreen is rulesScreenApp with INBOX holding two newsletters and one
// other message, and Newsletters one.
func testScreen(t *testing.T) (*RootApp, chan func()) {
	t.Helper()
	ra, _, queued, st := rulesScreenApp(t, screenConfig, "/")
	_ = st.AddMessages("test", "INBOX", []*mail.Envelope{
		{ID: "1", SortKey: 1, Subject: "a", From: []mail.Address{{Email: "news@x.io"}}},
		{ID: "2", SortKey: 2, Subject: "b", From: []mail.Address{{Email: "news@x.io"}}},
		{ID: "3", SortKey: 3, Subject: "c", From: []mail.Address{{Email: "bob@x.io"}}},
	})
	_ = st.AddMessages("test", "Newsletters", []*mail.Envelope{
		{ID: "4", SortKey: 4, Subject: "d", From: []mail.Address{{Email: "news@x.io"}}},
	})
	return ra, queued
}

func headerIs(ra *RootApp, want string) func() bool {
	return func() bool { return ra.ruleEditor.testHeader == want }
}

// drain runs what is queued now, without waiting.
func drain(queued chan func()) {
	for {
		select {
		case fn := <-queued:
			fn()
		case <-time.After(50 * time.Millisecond):
			return
		}
	}
}

const pressT = "test on INBOX: press t to test"

func TestRuleTest_nothingRunsUntilT(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	drain(queued)
	if ra.ruleEditor.testHeader != pressT {
		t.Fatalf("header = %q", ra.ruleEditor.testHeader)
	}
	pressRune(ra, 't')
	runUntil(t, queued, "test on t", headerIs(ra, "test on INBOX: 2 of 3 match"))
	if len(ra.ruleEditor.testLines) != 2 {
		t.Fatalf("lines = %q", ra.ruleEditor.testLines)
	}
	pressRune(ra, 'n') // another rule: no result
	drain(queued)
	if ra.ruleEditor.testHeader != pressT {
		t.Fatalf("new rule header = %q", ra.ruleEditor.testHeader)
	}
}

func TestRuleTest_changeMarksStale(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 't')
	runUntil(t, queued, "first test", headerIs(ra, "test on INBOX: 2 of 3 match"))
	pressRune(ra, 'e')
	toRow(t, ra, rowRegex, 0)
	setText(ra, "nomatch")
	drain(queued)
	if want := "test on INBOX: 2 of 3 match (rule changed — press t)"; !strings.Contains(drawText(ra.ruleEditor, 100, 30), want) {
		t.Fatalf("no %q in\n%s", want, drawText(ra.ruleEditor, 100, 30))
	}
	pressRune(ra, 't')
	runUntil(t, queued, "test after edit", headerIs(ra, "test on INBOX: 0 of 3 match"))
}

func TestRuleTest_testButton(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowRun, 0)
	pressKey(ra, tcell.KeyEnter)
	runUntil(t, queued, "Test button", headerIs(ra, "test on INBOX: 2 of 3 match"))
}

func TestRuleTest_tWhileTypingTypes(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowRegex, 0)
	pressKey(ra, tcell.KeyEnter)
	pressRune(ra, 't')
	drain(queued)
	if got := ra.ruleEditor.Form().Conds[0].Regex; got != "news@t" || ra.ruleEditor.testHeader != pressT {
		t.Fatalf("regex %q header %q", got, ra.ruleEditor.testHeader)
	}
}

func TestRuleTest_staleResultIgnored(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	drain(queued)
	pressRune(ra, 't')
	var held func()
	select {
	case held = <-queued: // the first run's result, held back
	case <-time.After(2 * time.Second):
		t.Fatal("no result")
	}
	pressRune(ra, 'e')
	f := ra.ruleEditor.Form()
	f.Conds[0].Regex = "bob@"
	ra.ruleEditor.SetForm(f)
	pressRune(ra, 't')
	runUntil(t, queued, "second test", headerIs(ra, "test on INBOX: 1 of 3 match"))
	held()
	if ra.ruleEditor.testHeader != "test on INBOX: 1 of 3 match" {
		t.Fatalf("stale result shown: %q", ra.ruleEditor.testHeader)
	}
}

func TestRuleTest_badRegexShowsDash(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowRegex, 0)
	setText(ra, "(")
	pressRune(ra, 't')
	runUntil(t, queued, "dash", headerIs(ra, "test on INBOX: —"))
}

func TestRuleTest_folderPicker(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowTest, 0)
	pressKey(ra, tcell.KeyEnter)
	if items := ra.rulePicker.Items(); slices.Contains(items, "All Mail") || !slices.Contains(items, "Newsletters") {
		t.Fatalf("items = %v", items)
	}
	pick(t, ra, "Newsletters")
	runUntil(t, queued, "test on Newsletters", headerIs(ra, "test on Newsletters: 1 of 1 match"))
	if !slices.Contains(ra.ruleEditor.testLines, "… 1 already in Newsletters") {
		t.Fatalf("lines = %q", ra.ruleEditor.testLines)
	}
}

func TestRuleTest_noLocalCopy(t *testing.T) {
	ra, _ := testScreen(t)
	ra.stopRules()
	ra.store, ra.rules = nil, nil
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 't')
	if frontPage(ra) != pageRules || !strings.HasPrefix(ra.ruleEditor.testHeader, "Test needs the local copy") {
		t.Fatalf("page %q header %q", frontPage(ra), ra.ruleEditor.testHeader)
	}
}

// A result for the rule as it was when t was pressed, arriving after a
// change, is marked as older than the rule.
func TestRuleTest_resultAfterChangeIsStale(t *testing.T) {
	ra, queued := testScreen(t)
	ra.runCommand("rules", nil, nil)
	drain(queued)
	pressRune(ra, 'e')
	pressRune(ra, 't')
	var held func()
	select {
	case held = <-queued:
	case <-time.After(2 * time.Second):
		t.Fatal("no result")
	}
	f := ra.ruleEditor.Form()
	f.Conds[0].Regex = "bob@"
	ra.ruleEditor.SetForm(f)
	held()
	if out := drawText(ra.ruleEditor, 100, 30); !strings.Contains(out, "2 of 3 match (rule changed — press t)") {
		t.Fatalf("late result not marked:\n%s", out)
	}
}
