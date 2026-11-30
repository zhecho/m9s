package view

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

const screenConfig = "accounts:\n" +
	"  - name: test\n" +
	"    imap:\n" +
	"      user: test@x.io\n" +
	"    rules:\n" +
	"      # my rules\n" +
	"      - name: news\n" +
	"        when:\n" +
	"          - headers: [From]\n" +
	"            regex: 'news@'\n" +
	"        move: Newsletters\n" +
	"  - name: work\n" +
	"    imap:\n" +
	"      user: work@x.io\n"

// rulesScreenApp is a wired app with accounts test (a rulesStub with the
// given folders and delimiter, its rules from cfgText) and work, a local
// copy, and the config file at ra.configPath.
func rulesScreenApp(t *testing.T, cfgText, delim string, folders ...string) (*RootApp, *rulesStub, chan func(), *store.Store) {
	t.Helper()
	if len(folders) == 0 {
		folders = []string{"INBOX", "Newsletters", "All Mail"}
	}
	stub := &rulesStub{adminStub{all: folders, delim: delim}}
	ra := newWiredRootApp(t, "test", "work")
	ra.engines["test"] = stub
	st := store.NewMemory()
	ra.SetStore(st)
	t.Cleanup(ra.stopRules)
	fs, _ := stub.Folders(context.Background())
	ra.handleEvent(msync.FoldersUpdated{AccountName: "test", Folders: fs})
	queued := make(chan func(), 64)
	ra.deliver = func(fn func()) { queued <- fn }
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(cfgText), 0o600); err != nil {
		t.Fatal(err)
	}
	ra.SetConfigPath(path)
	cfg, err := config.LoadFromBytes([]byte(cfgText))
	if err != nil {
		t.Fatal(err)
	}
	ra.manager.Active().Config.Rules = cfg.Accounts[0].Rules
	ra.uiApp.SetFocus(ra.folders)
	ra.setPane(paneFolders)
	return ra, stub, queued, st
}

// press sends ev as the terminal would: the app's keys first, then the
// page and the primitive with focus.
func press(ra *RootApp, ev *tcell.EventKey) {
	if ev = ra.uiApp.GetInputCapture()(ev); ev == nil {
		return
	}
	ra.uiApp.Pages.InputHandler()(ev, func(p tview.Primitive) { ra.uiApp.SetFocus(p) })
}

func pressRune(ra *RootApp, r rune)     { press(ra, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)) }
func pressKey(ra *RootApp, k tcell.Key) { press(ra, tcell.NewEventKey(k, 0, tcell.ModNone)) }
func pressText(ra *RootApp, s string) {
	for _, r := range s {
		pressRune(ra, r)
	}
}

// toRow moves the editor's cursor to the n-th row of kind.
func toRow(t *testing.T, ra *RootApp, kind rowKind, n int) {
	t.Helper()
	pressKey(ra, tcell.KeyHome)
	for range 40 {
		if ra.ruleEditor.Row().Kind == kind {
			if n == 0 {
				return
			}
			n--
		}
		pressRune(ra, 'j')
	}
	t.Fatalf("no row %v", kind)
}

// pick chooses item in the open picker.
func pick(t *testing.T, ra *RootApp, item string) {
	t.Helper()
	if ra.rulePicker == nil || !ra.rulePicker.Select(item) {
		t.Fatalf("no %q to pick", item)
	}
	pressKey(ra, tcell.KeyEnter)
}

func setText(ra *RootApp, s string) {
	pressKey(ra, tcell.KeyEnter)
	pressKey(ra, tcell.KeyCtrlU)
	pressText(ra, s)
	pressKey(ra, tcell.KeyEnter)
}

func TestRulesScreen_colonRulesOpensPage(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	if frontPage(ra) != pageRules || ra.rulesList.Title() != "Rules · test" {
		t.Fatalf("page %q title %q", frontPage(ra), ra.rulesList.Title())
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.rulesList) {
		t.Fatal("focus not on the rules list")
	}
	if f := ra.ruleEditor.Form(); f.Name != "news" || ra.ruleEditor.Editing() {
		t.Fatalf("editor shows %q editing %v", f.Name, ra.ruleEditor.Editing())
	}
}

func TestRulesScreen_qReturnsWithMainUntouched(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	inbox := &mail.Folder{Name: "INBOX", Delimiter: "/"}
	ra.currentFolder = inbox
	ra.runCommand("rules", nil, nil)
	pressRune(ra, ']')
	if ra.rulesList.Title() != "Rules · work" || ra.rulesList.Selected() != -1 {
		t.Fatalf("title %q selected %d", ra.rulesList.Title(), ra.rulesList.Selected())
	}
	pressRune(ra, 'q')
	if frontPage(ra) != pageMain || ra.manager.Active().Name != "test" || ra.currentFolder != inbox {
		t.Fatalf("page %q active %q", frontPage(ra), ra.manager.Active().Name)
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.folders) {
		t.Fatal("focus not back on the folders")
	}
}

func TestRulesScreen_newRuleSaves(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'n')
	if ra.uiApp.GetFocus() != tview.Primitive(ra.ruleEditor) || !ra.ruleEditor.Editing() {
		t.Fatal("n did not open the editor")
	}
	setText(ra, "junk")
	toRow(t, ra, rowMatch, 0)
	pressKey(ra, tcell.KeyEnter)
	pick(t, ra, "Anything")
	toRow(t, ra, rowRegex, 0)
	setText(ra, "casino")
	toRow(t, ra, rowAction, 0)
	pressKey(ra, tcell.KeyEnter)
	pick(t, ra, "Trash")
	toRow(t, ra, rowSave, 0)
	pressKey(ra, tcell.KeyEnter)

	cfg, err := config.Load(ra.configPath)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Rule{Name: "junk", When: []config.Condition{{Any: "casino"}}, Delete: true}
	if rules := cfg.Accounts[0].Rules; len(rules) != 2 || rules[1].Name != want.Name || rules[1].When[0].Any != "casino" || !rules[1].Delete {
		t.Fatalf("file rules = %+v", rules)
	}
	if len(ra.manager.Active().Config.Rules) != 2 || ra.rulesList.Selected() != 1 || ra.ruleEditor.Editing() {
		t.Fatal("screen not updated after save")
	}
	if got := ra.uiApp.StatusBar.FlashText(); !strings.Contains(got, "Saved rule junk") {
		t.Fatalf("flash = %q", got)
	}
}

func TestRulesScreen_editKeepsCommentsAndOtherLines(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowRegex, 0)
	setText(ra, "news@|digest")
	toRow(t, ra, rowSave, 0)
	pressKey(ra, tcell.KeyEnter)
	want := strings.Replace(screenConfig, "'news@'", "'news@|digest'", 1)
	if got := fileText(t, ra.configPath); got != want {
		t.Fatalf("file:\n%s\nwant:\n%s", got, want)
	}
}

func TestRulesScreen_saveRefusedWithCheckMessage(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	cases := []struct {
		name, regex, want string
	}{
		{"news", "x", "duplicate rule name"},
		{"x", "", "headers needs regex"},
		{"x", "(", "missing closing )"},
	}
	for _, c := range cases {
		pressRune(ra, 'n')
		setText(ra, c.name)
		toRow(t, ra, rowRegex, 0)
		setText(ra, c.regex)
		toRow(t, ra, rowAction, 0)
		pressKey(ra, tcell.KeyEnter)
		pick(t, ra, "Trash")
		toRow(t, ra, rowSave, 0)
		pressKey(ra, tcell.KeyEnter)
		if got := ra.uiApp.StatusBar.FlashText(); !strings.Contains(got, c.want) {
			t.Errorf("%+v: flash = %q", c, got)
		}
		if fileText(t, ra.configPath) != screenConfig || !ra.ruleEditor.Editing() {
			t.Fatalf("%+v: file changed or editor closed", c)
		}
		ra.ruleEditor.Load(ruleForm{}, "", false) // leave without the dialog
		ra.uiApp.SetFocus(ra.rulesList)
	}
}

func TestRulesScreen_discardDialogOnEveryExit(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	setText(ra, "news2")
	exits := []func(){
		func() { pressKey(ra, tcell.KeyEscape) },
		func() { toRow(t, ra, rowCancel, 0); pressKey(ra, tcell.KeyEnter) },
		func() { pressRune(ra, 'q') },
		func() { pressRune(ra, ']') },
	}
	for i, exit := range exits {
		exit()
		if !ra.uiApp.Pages.HasPage("delete-modal") || ra.testDeleteModalText != "Discard changes to news?" || ra.testDeleteFocus != 1 {
			t.Fatalf("exit %d: dialog %q", i, ra.testDeleteModalText)
		}
		ra.testDeleteModalDone(1, "Keep editing")
		if !ra.ruleEditor.Dirty() || frontPage(ra) != pageRules || ra.rulesList.Title() != "Rules · test" {
			t.Fatalf("exit %d: keep editing lost the edit", i)
		}
	}
	pressKey(ra, tcell.KeyEscape)
	ra.testDeleteModalDone(0, "Discard")
	if ra.ruleEditor.Editing() || ra.ruleEditor.Form().Name != "news" || ra.uiApp.GetFocus() != tview.Primitive(ra.rulesList) {
		t.Fatal("discard did not go back to the list")
	}
}

func TestRulesScreen_folderPickerListsAllFoldersSlashForm(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, ".", "INBOX", "Newsletters", "Finance.Invoices", "All Mail")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'n')
	toRow(t, ra, rowFolder, 0)
	pressKey(ra, tcell.KeyEnter)
	items := ra.rulePicker.Items()
	if !slices.Contains(items, "INBOX") || !slices.Contains(items, "Finance/Invoices") || slices.Contains(items, "All Mail") {
		t.Fatalf("items = %v", items)
	}
	pick(t, ra, "Finance/Invoices")
	if got := ra.ruleEditor.Form().Folder; got != "Finance/Invoices" {
		t.Fatalf("folder = %q", got)
	}
}

func TestRulesScreen_missingFolderNote(t *testing.T) {
	cfg := strings.Replace(screenConfig, "move: Newsletters", "move: Nope", 1)
	ra, _, _, _ := rulesScreenApp(t, cfg, "/")
	ra.runCommand("rules", nil, nil)
	if got := ra.ruleEditor.note; got != `no folder "Nope" on test` {
		t.Fatalf("note = %q", got)
	}
	if text, _ := ra.rulesList.GetItemText(0); !strings.HasPrefix(text, "[") {
		t.Fatalf("off rule not coloured: %q", text)
	}
	pressRune(ra, 'e')
	toRow(t, ra, rowFolder, 0)
	pressKey(ra, tcell.KeyEnter)
	if items := ra.rulePicker.Items(); items[0] != "Nope (missing)" {
		t.Fatalf("items = %v", items)
	}
}

func TestRulesScreen_otherHeaderPrompt(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'n')
	toRow(t, ra, rowHeaders, 0)
	pressKey(ra, tcell.KeyEnter)
	p := ra.ruleHeaderPicker
	if p == nil || !slices.Contains(p.Names(), otherHeader) {
		t.Fatal("no header picker")
	}
	p.list.SetCurrentItem(slices.Index(p.Names(), otherHeader))
	pressRune(ra, ' ')
	pressKey(ra, tcell.KeyEnter)
	if !ra.promptOpen || ra.promptHost != ra.rulesPage {
		t.Fatal("no header prompt on the Rules page")
	}
	for _, r := range "X-Mailer" {
		ra.prompt.InputHandler()(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone), func(tview.Primitive) {})
	}
	ra.prompt.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
	if got := ra.ruleEditor.Form().Conds[0].Headers; !slices.Equal(got, []string{"From", "X-Mailer"}) {
		t.Fatalf("headers = %v", got)
	}
	if ra.uiApp.GetFocus() != tview.Primitive(ra.ruleEditor) {
		t.Fatal("focus not back on the editor")
	}
}

const threeRules = "accounts:\n" +
	"  - name: test\n" +
	"    imap:\n" +
	"      user: test@x.io\n" +
	"    rules:\n" +
	"      - name: a\n        when:\n          - any: 'a'\n        delete: true\n" +
	"      - name: b\n        when:\n          - any: 'b'\n        delete: true\n" +
	"      - name: c\n        when:\n          - any: 'c'\n        delete: true\n" +
	"  - name: work\n" +
	"    imap:\n" +
	"      user: work@x.io\n"

func ruleOrder(t *testing.T, ra *RootApp) []string {
	t.Helper()
	cfg, err := config.Load(ra.configPath)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range cfg.Accounts[0].Rules {
		names = append(names, r.Name)
	}
	return names
}

func TestRulesScreen_deleteAsksThenWrites(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, threeRules, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'j')
	pressRune(ra, 'd')
	if ra.testDeleteModalText != "Delete rule b?" || ra.testDeleteFocus != 1 || !ra.testDeleteButtons[0].Danger {
		t.Fatalf("dialog %q focus %d", ra.testDeleteModalText, ra.testDeleteFocus)
	}
	ra.testDeleteModalDone(1, "Cancel")
	if got := ruleOrder(t, ra); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("cancel wrote: %v", got)
	}
	pressRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	if got := ruleOrder(t, ra); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("rules = %v", got)
	}
	if len(ra.manager.Active().Config.Rules) != 2 || ra.rulesList.Selected() != 1 {
		t.Fatalf("screen not updated: selected %d", ra.rulesList.Selected())
	}
}

func TestRulesScreen_JKReorder(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, threeRules, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'J')
	if got := ruleOrder(t, ra); !slices.Equal(got, []string{"b", "a", "c"}) || ra.rulesList.Selected() != 1 {
		t.Fatalf("J: %v selected %d", got, ra.rulesList.Selected())
	}
	pressRune(ra, 'K')
	if got := ruleOrder(t, ra); !slices.Equal(got, []string{"a", "b", "c"}) || ra.rulesList.Selected() != 0 {
		t.Fatalf("K: %v selected %d", got, ra.rulesList.Selected())
	}
	before := fileText(t, ra.configPath)
	pressRune(ra, 'K') // first: nothing above
	pressRune(ra, 'j')
	pressRune(ra, 'j')
	pressRune(ra, 'J') // last: nothing below
	if fileText(t, ra.configPath) != before {
		t.Fatal("a move past an end wrote the file")
	}
}

func TestRulesScreen_deleteLastRule(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	cfg, err := config.Load(ra.configPath)
	if err != nil || cfg.Accounts[0].Rules != nil {
		t.Fatalf("reload: %v %+v", err, cfg)
	}
	if ra.manager.Active().Config.Rules != nil || ra.ruleEditor.empty != noRules {
		t.Fatal("screen not empty")
	}
	if out := drawText(ra.ruleEditor, 60, 6); !strings.Contains(out, noRules) {
		t.Fatalf("draw:\n%s", out)
	}
}

// The config edited by hand after m9s loaded it: d on b must not delete
// whatever rule now sits where b was.
func TestRulesScreen_fileChangedOutsideRefused(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, threeRules, "/")
	ra.runCommand("rules", nil, nil)
	drifted := strings.Replace(threeRules, "      - name: b\n        when:\n          - any: 'b'\n        delete: true\n", "", 1)
	if err := os.WriteFile(ra.configPath, []byte(drifted), 0o600); err != nil {
		t.Fatal(err)
	}
	pressRune(ra, 'j')
	pressRune(ra, 'd')
	ra.testDeleteModalDone(0, "Delete")
	if fileText(t, ra.configPath) != drifted {
		t.Fatal("the file was changed")
	}
	if got := ra.uiApp.StatusBar.FlashText(); !strings.Contains(got, "changed since m9s loaded it") {
		t.Fatalf("flash = %q", got)
	}
}

// Save without a change writes nothing, so the rule keeps its comments.
func TestRulesScreen_saveWithoutChangeWritesNothing(t *testing.T) {
	cfg := strings.Replace(screenConfig, "        move: Newsletters\n", "        move: Newsletters # where they go\n", 1)
	ra, _, _, _ := rulesScreenApp(t, cfg, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowSave, 0)
	pressKey(ra, tcell.KeyEnter)
	if fileText(t, ra.configPath) != cfg || ra.ruleEditor.Editing() {
		t.Fatal("unchanged save rewrote the rule or kept editing")
	}
}

func TestRulesScreen_helpOpensAndReturns(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, '?')
	if frontPage(ra) != pageHelp {
		t.Fatalf("page = %q", frontPage(ra))
	}
	ra.closeHelp()
	if frontPage(ra) != pageRules || ra.uiApp.GetFocus() != tview.Primitive(ra.rulesList) {
		t.Fatalf("back on %q", frontPage(ra))
	}
	pressRune(ra, 'q') // and the Rules screen still goes back to the main page
	if frontPage(ra) != pageMain {
		t.Fatalf("q went to %q", frontPage(ra))
	}
}

func TestRulesScreen_questionMarkTypesWhileTyping(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowRegex, 0)
	pressKey(ra, tcell.KeyEnter)
	pressRune(ra, '?')
	if frontPage(ra) != pageRules || ra.ruleEditor.Form().Conds[0].Regex != "news@?" {
		t.Fatalf("page %q regex %q", frontPage(ra), ra.ruleEditor.Form().Conds[0].Regex)
	}
}

func TestRulesScreen_hintsWhilePickerOpen(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	toRow(t, ra, rowAction, 0)
	pressKey(ra, tcell.KeyEnter)
	ra.refreshHints()
	if text := ra.uiApp.Header.HintsText(); !strings.Contains(text, "Remove condition") || strings.Contains(text, "Compose") {
		t.Fatalf("hints = %q", text)
	}
}

func TestRulesScreen_helpWhileEditing(t *testing.T) {
	ra, _, _, _ := rulesScreenApp(t, screenConfig, "/")
	ra.runCommand("rules", nil, nil)
	pressRune(ra, 'e')
	setText(ra, "news2")
	pressRune(ra, '?')
	if frontPage(ra) != pageHelp {
		t.Fatalf("page = %q", frontPage(ra))
	}
	ra.closeHelp()
	if frontPage(ra) != pageRules || ra.uiApp.GetFocus() != tview.Primitive(ra.ruleEditor) || !ra.ruleEditor.Editing() || ra.ruleEditor.Form().Name != "news2" {
		t.Fatal("help lost the edit")
	}
}
