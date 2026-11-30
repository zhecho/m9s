package view

import (
	"regexp"
	"strings"
	"testing"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
)

func from(addr string) *mail.Envelope {
	return &mail.Envelope{ID: "9", Subject: "s", From: []mail.Address{{Name: "News", Email: addr}}}
}

func TestSenderRule_fromAddress(t *testing.T) {
	f, ok := senderRule(from("news@Substack.com"), nil)
	if !ok || f.Name != "substack.com" || f.Trash || f.Folder != "" || len(f.Conds) != 1 {
		t.Fatalf("form = %+v", f)
	}
	c := f.Conds[0]
	if c.Kind != matchHeaders || len(c.Headers) != 1 || c.Headers[0] != "From" || c.Regex != `(?i)(^|[<\s,])news@Substack\.com($|[>\s,])` {
		t.Fatalf("cond = %+v", c)
	}
	re := regexp.MustCompile(c.Regex)
	for _, v := range []string{"News <news@substack.com>", "news@substack.com", "a@b.c, news@substack.com"} {
		if !re.MatchString(v) {
			t.Errorf("does not match %q", v)
		}
	}
	for _, v := range []string{"news@substackXcom", "renews@substack.com", "<news@substack.com.evil.io>"} {
		if re.MatchString(v) {
			t.Errorf("matches %q", v)
		}
	}
}

func TestSenderRule_metacharacters(t *testing.T) {
	f, _ := senderRule(from("a+b@x.io"), nil)
	if f.Conds[0].Regex != `(?i)(^|[<\s,])a\+b@x\.io($|[>\s,])` || !regexp.MustCompile(f.Conds[0].Regex).MatchString("<a+b@x.io>") {
		t.Fatalf("regex = %q", f.Conds[0].Regex)
	}
}

func TestSenderRule_nameSteps(t *testing.T) {
	f, _ := senderRule(from("n@x.io"), []config.Rule{{Name: "x.io"}, {Name: "x.io 2"}})
	if f.Name != "x.io 3" {
		t.Fatalf("name = %q", f.Name)
	}
}

func TestSenderRule_noSender(t *testing.T) {
	if _, ok := senderRule(&mail.Envelope{}, nil); ok {
		t.Fatal("a rule without a sender")
	}
}

// fromSenderApp is rulesScreenApp with env selected in the mail list.
func fromSenderApp(t *testing.T, env *mail.Envelope) *RootApp {
	t.Helper()
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.currentFolder = &mail.Folder{Name: "INBOX", Delimiter: "/"}
	ra.selectedEnv = env
	ra.uiApp.SetFocus(ra.maillist)
	ra.setPane(paneMailList)
	return ra
}

func TestRulesFromSender_mailListOpensNewRule(t *testing.T) {
	ra := fromSenderApp(t, from("news@x.io"))
	sendRune(ra, 'F')
	if frontPage(ra) != pageRules || !ra.ruleEditor.Editing() || ra.ruleIndex != -1 {
		t.Fatalf("page %q editing %v index %d", frontPage(ra), ra.ruleEditor.Editing(), ra.ruleIndex)
	}
	if ra.ruleEditor.Row().Kind != rowFolder || ra.uiApp.GetFocus() != tview.Primitive(ra.ruleEditor) {
		t.Fatalf("cursor on %v", ra.ruleEditor.Row().Kind)
	}
	if ra.ruleEditor.note != "rule news already takes this message" || ra.ruleEditor.Form().Name != "x.io" {
		t.Fatalf("note %q name %q", ra.ruleEditor.note, ra.ruleEditor.Form().Name)
	}
}

func TestRulesFromSender_noSenderFlash(t *testing.T) {
	ra := fromSenderApp(t, &mail.Envelope{ID: "9"})
	sendRune(ra, 'F')
	if got := ra.uiApp.StatusBar.FlashText(); got != "No sender address to make a rule from" || frontPage(ra) != pageMain {
		t.Fatalf("flash %q page %q", got, frontPage(ra))
	}
}

func TestRulesFromSender_readerReturns(t *testing.T) {
	ra := fromSenderApp(t, nil)
	ra.currentMsg = &mail.Message{Envelope: from("bob@y.io")}
	ra.uiApp.Pages.SwitchToPage(pageReader)
	ra.uiApp.SetFocus(ra.reader)
	sendRune(ra, 'F')
	if frontPage(ra) != pageRules || ra.ruleEditor.note != "" {
		t.Fatalf("page %q note %q", frontPage(ra), ra.ruleEditor.note)
	}
	pressRune(ra, 'q')
	if ra.uiApp.Pages.HasPage("delete-modal") {
		ra.testDeleteModalDone(0, "Discard")
	}
	if frontPage(ra) != pageReader || ra.uiApp.GetFocus() != tview.Primitive(ra.reader) {
		t.Fatalf("back on %q", frontPage(ra))
	}
}

func TestRulesFromSender_saveAddsRule(t *testing.T) {
	ra := fromSenderApp(t, from("news@x.io"))
	sendRune(ra, 'F')
	pressKey(ra, tcell.KeyEnter)
	pick(t, ra, "Newsletters")
	toRow(t, ra, rowSave, 0)
	pressKey(ra, tcell.KeyEnter)
	text := fileText(t, ra.configPath)
	want := "      - name: x.io\n        when:\n          - headers: [From]\n            regex: '(?i)(^|[<\\s,])news@x\\.io($|[>\\s,])'\n        move: Newsletters\n"
	if !strings.Contains(text, want) {
		t.Fatalf("file:\n%s", text)
	}
}
