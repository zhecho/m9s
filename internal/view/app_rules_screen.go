package view

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	tcell "github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/rules"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

// pageRules is the Rules screen :rules opens.
const pageRules = "rules"

// pageRulePicker is any list the Rules screen's editor picks from.
const pageRulePicker = "rule-picker"

// noRules is what the editor says for an account without rules.
const noRules = "No rules — n makes one"

// buildRulesPage makes the Rules screen: header, the rules list where the
// Folders pane is, the editor beside it, the status bar.
func (ra *RootApp) buildRulesPage() {
	skin := ra.uiApp.Skin
	ra.rulesList = NewRulesList(skin)
	ra.ruleEditor = NewRuleEditor(skin)
	body := tview.NewFlex().
		AddItem(ra.rulesList, 22, 0, true).
		AddItem(ra.ruleEditor, 0, 1, false)
	ra.rulesPage = tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(ra.uiApp.Header, ui.HeaderHeight, 0, false).
		AddItem(body, 0, 1, true).
		AddItem(ra.uiApp.StatusBar, 1, 0, false)
	ra.rulesPage.SetInputCapture(ra.rulesKey)
	ra.uiApp.Pages.AddPage(pageRules, ra.rulesPage, true, false)

	ra.rulesList.SetOnHover(func(i int) {
		if !ra.ruleEditor.Editing() {
			ra.showRule(i)
		}
	})
	ra.ruleEditor.SetOnPick(ra.pickRuleRow)
	ra.ruleEditor.SetOnSave(ra.saveRule)
	ra.ruleEditor.SetOnCancel(func() { ra.leaveRuleEdit(func() {}) })
	ra.ruleEditor.SetOnChange(func() {
		if ra.ruleTestShown {
			ra.ruleEditor.SetTestStale(true)
		}
	})
	ra.ruleEditor.SetOnRun(ra.runRuleTestNow)
}

// rulesAcct is the account the Rules screen shows and its engine (nil when
// it has none yet).
func (ra *RootApp) rulesAcct() (*mail.Account, msync.Account) {
	for _, a := range ra.manager.All() {
		if a.Name == ra.rulesAccount {
			return a, ra.engines[a.Name]
		}
	}
	return nil, nil
}

// accountRules are acct's rules, none without a config.
func accountRules(acct *mail.Account) []config.Rule {
	if acct == nil || acct.Config == nil {
		return nil
	}
	return acct.Config.Rules
}

// showRules opens the Rules screen on the active account.
func (ra *RootApp) showRules() {
	acct := ra.manager.Active()
	if acct == nil {
		return
	}
	if ra.rulesPage == nil {
		ra.buildRulesPage()
	}
	ra.rulesReturn = ra.uiApp.GetFocus()
	ra.rulesReturnPage, _ = ra.uiApp.Pages.GetFrontPage()
	ra.rulesOpen = true
	ra.rulesAccount = acct.Name
	ra.ruleTestFolder = "INBOX"
	ra.uiApp.Pages.SwitchToPage(pageRules)
	ra.loadRules(0)
	ra.uiApp.SetFocus(ra.rulesList)
	ra.refreshHints()
}

// closeRules goes back to the main page and the pane that had focus.
func (ra *RootApp) closeRules() {
	ra.stopRuleTest()
	ra.rulesOpen = false
	page := ra.rulesReturnPage
	if page == "" || page == pageRules {
		page = pageMain
	}
	ra.rulesReturnPage = ""
	ra.uiApp.Pages.SwitchToPage(page)
	focus := ra.rulesReturn
	if focus == nil {
		focus = ra.folders
	}
	ra.rulesReturn = nil
	ra.uiApp.SetFocus(focus)
	ra.refreshHints()
}

// loadRules lists the account's rules, the cursor on rule sel, and shows it.
func (ra *RootApp) loadRules(sel int) {
	acct, eng := ra.rulesAcct()
	list := accountRules(acct)
	off := map[string]bool{}
	for _, r := range list {
		if ra.offNote(acct, eng, r) != "" {
			off[r.Name] = true
		}
	}
	ra.rulesList.SetRules(ra.rulesAccount, list, off)
	ra.rulesList.Select(min(sel, len(list)-1))
	ra.showRule(ra.rulesList.Selected())
}

// showRule shows rule i read-only.
func (ra *RootApp) showRule(i int) {
	acct, eng := ra.rulesAcct()
	list := accountRules(acct)
	if i < 0 || i >= len(list) {
		ra.stopRuleTest()
		ra.ruleEditor.ShowText(noRules)
		return
	}
	ra.ruleEditor.Load(formOf(list[i]), list[i].Name, false)
	ra.ruleEditor.SetNote(ra.offNote(acct, eng, list[i]))
	ra.resetRuleTest()
}

// offNote says why r is switched off (its folder is missing), "" when it
// is not.
func (ra *RootApp) offNote(acct *mail.Account, eng msync.Account, r config.Rule) string {
	if r.Delete || eng == nil || rules.HasFolder(eng, r.Move) {
		return ""
	}
	text := fmt.Sprintf("no folder %q on %s", r.Move, acct.Name)
	if meant := rules.SuggestFolder(eng, r.Move); meant != "" {
		text += fmt.Sprintf(" (did you mean %q?)", meant)
	}
	return text
}

// rulesKey handles the Rules screen's keys before the list or the editor.
func (ra *RootApp) rulesKey(ev *tcell.EventKey) *tcell.EventKey {
	if ra.promptOpen {
		return ev
	}
	action := ra.uiApp.KeyMap.Lookup(ev)
	if ra.ruleEditor.Editing() {
		if ra.ruleEditor.Typing() {
			return ev
		}
		switch action {
		case ui.ActionHelp:
			ra.showHelp() // q brings the edit back as it was
			return nil
		case ui.ActionBack:
			ra.leaveRuleEdit(ra.closeRules)
			return nil
		case ui.ActionSwitchAccountNext, ui.ActionSwitchAccountPrev:
			ra.leaveRuleEdit(func() { ra.switchRulesAccount(action == ui.ActionSwitchAccountNext) })
			return nil
		}
		return ev
	}
	if ra.uiApp.GetFocus() == tview.Primitive(ra.ruleEditor) { // read-only: j/k scroll it
		switch {
		case ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyTab || ev.Key() == tcell.KeyBacktab || action == ui.ActionFocusLeft:
			ra.uiApp.SetFocus(ra.rulesList)
			ra.refreshHints()
			return nil
		case action == ui.ActionNavigateDown || action == ui.ActionNavigateUp:
			return ev
		}
	}
	switch {
	case action == ui.ActionBack || ev.Key() == tcell.KeyEscape:
		ra.closeRules()
	case action == ui.ActionNewFolder:
		ra.newRule()
	case action == ui.ActionEdit || ev.Key() == tcell.KeyEnter:
		ra.editRule()
	case action == ui.ActionDelete:
		ra.deleteRule()
	case action == ui.ActionScrollPreviewDown:
		ra.moveRule(1)
	case action == ui.ActionScrollPreviewUp:
		ra.moveRule(-1)
	case action == ui.ActionSwitchAccountNext || action == ui.ActionSwitchAccountPrev:
		ra.switchRulesAccount(action == ui.ActionSwitchAccountNext)
	case action == ui.ActionLog || ev.Key() == tcell.KeyTab:
		ra.uiApp.SetFocus(ra.ruleEditor)
		ra.refreshHints()
	case action == ui.ActionNavigateDown:
		return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	case action == ui.ActionNavigateUp:
		return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
	case ev.Key() == tcell.KeyRune && ev.Rune() == 't':
		ra.runRuleTestNow()
	case action == ui.ActionHelp:
		ra.showHelp() // q brings it back here
	case action == ui.ActionCommandBar:
		return nil // the main page's, not here
	default:
		return ev
	}
	return nil
}

// switchRulesAccount shows the next (or previous) account's rules; the
// app's active account stays.
func (ra *RootApp) switchRulesAccount(next bool) {
	all := ra.manager.All()
	i := slices.IndexFunc(all, func(a *mail.Account) bool { return a.Name == ra.rulesAccount })
	if i < 0 || len(all) < 2 {
		return
	}
	if next {
		i = (i + 1) % len(all)
	} else {
		i = (i - 1 + len(all)) % len(all)
	}
	ra.rulesAccount = all[i].Name
	ra.ruleTestFolder = "INBOX"
	ra.loadRules(0)
	ra.uiApp.SetFocus(ra.rulesList)
	ra.refreshHints()
}

// newRule opens the editor on a new rule; it joins the list when saved.
func (ra *RootApp) newRule() {
	if acct, _ := ra.rulesAcct(); acct == nil || acct.Config == nil {
		return
	}
	ra.ruleIndex = -1
	ra.ruleEditor.Load(newRuleForm(), "new rule", true)
	ra.resetRuleTest()
	ra.uiApp.SetFocus(ra.ruleEditor)
	ra.refreshHints()
}

// editRule opens the editor on the rule under the cursor.
func (ra *RootApp) editRule() {
	acct, eng := ra.rulesAcct()
	list := accountRules(acct)
	i := ra.rulesList.Selected()
	if i < 0 || i >= len(list) {
		return
	}
	ra.ruleIndex = i
	ra.ruleEditor.Load(formOf(list[i]), list[i].Name, true)
	ra.ruleEditor.SetNote(ra.offNote(acct, eng, list[i])) // the test shown is this rule's: kept
	ra.uiApp.SetFocus(ra.ruleEditor)
	ra.refreshHints()
}

// leaveRuleEdit ends the edit and then does then; with changes it asks
// first, and Keep editing leaves everything as it is.
func (ra *RootApp) leaveRuleEdit(then func()) {
	end := func() {
		ra.showRule(ra.rulesList.Selected())
		ra.uiApp.SetFocus(ra.rulesList)
		ra.refreshHints()
		then()
	}
	if !ra.ruleEditor.Dirty() {
		end()
		return
	}
	text := "Discard this new rule?"
	if ra.ruleIndex >= 0 {
		text = fmt.Sprintf("Discard changes to %s?", ra.ruleEditor.orig.Name)
	}
	ra.showDeleteDialog(text, []ui.DialogButton{{Label: "Discard", Danger: true}, {Label: "Keep editing"}}, 1,
		func(label string) {
			if label == "Discard" {
				end()
			}
		})
}

// saveRule writes the rule being edited to the config.
func (ra *RootApp) saveRule() {
	acct, eng := ra.rulesAcct()
	if acct == nil || acct.Config == nil {
		return
	}
	if ra.ruleIndex >= 0 && !ra.ruleEditor.Dirty() {
		ra.leaveRuleEdit(func() {}) // nothing to write: the rule keeps its lines
		return
	}
	rule := ra.ruleEditor.Form().Rule()
	e := config.RuleEdit{Account: acct.Name, Op: config.RuleAdd, Rule: rule}
	at := len(acct.Config.Rules)
	if ra.ruleIndex >= 0 {
		e.Op, e.Index, at = config.RuleReplace, ra.ruleIndex, ra.ruleIndex
	}
	if err := ra.writeRuleEdit(acct, eng, e); err != nil {
		ra.ruleEditor.SetNote(err.Error())
		return
	}
	ra.loadRules(at)
	ra.uiApp.SetFocus(ra.rulesList)
	ra.refreshHints()
	ra.uiApp.StatusBar.Info("Saved rule " + rule.Name + " — r on a folder applies it")
}

// writeRuleEdit checks e on acct's rules, writes it to the config file and
// gives the rules runner the new rules. The error is on the status bar.
func (ra *RootApp) writeRuleEdit(acct *mail.Account, eng msync.Account, e config.RuleEdit) error {
	e.Expect = []string{}
	for _, r := range acct.Config.Rules {
		e.Expect = append(e.Expect, r.Name)
	}
	next := config.Account{Rules: acct.Config.Rules}
	e.Apply(&next)
	if err := config.ValidateRules(acct.Name, next.Rules); err != nil {
		ra.uiApp.StatusBar.Error(err.Error())
		return err
	}
	changes, err := config.EditRulesFile(ra.configPath, e)
	if err != nil {
		err = fmt.Errorf("config not updated: %w", err)
		ra.uiApp.StatusBar.Error(err.Error())
		return err
	}
	if len(changes) > 0 {
		ui.AppLog.Info("[%s] config updated: %s", acct.Name, strings.Join(changes, "; "))
	}
	acct.Config.Rules = next.Rules
	if eng != nil {
		ra.rulesRunner(acct, eng)
	}
	return nil
}

// deleteRule asks, then deletes the rule under the cursor from the config.
func (ra *RootApp) deleteRule() {
	acct, eng := ra.rulesAcct()
	list := accountRules(acct)
	i := ra.rulesList.Selected()
	if i < 0 || i >= len(list) {
		return
	}
	ra.showDeleteDialog(fmt.Sprintf("Delete rule %s?", list[i].Name),
		[]ui.DialogButton{{Label: "Delete", Danger: true}, {Label: "Cancel"}}, 1,
		func(label string) {
			if label != "Delete" {
				return
			}
			if ra.writeRuleEdit(acct, eng, config.RuleEdit{Account: acct.Name, Op: config.RuleDelete, Index: i}) == nil {
				ra.loadRules(i)
				ra.uiApp.StatusBar.Info("Deleted rule " + list[i].Name)
			}
		})
}

// moveRule moves the rule under the cursor down (delta 1) or up (-1) one
// place, at once in the config; the cursor follows it.
func (ra *RootApp) moveRule(delta int) {
	acct, eng := ra.rulesAcct()
	list := accountRules(acct)
	i := ra.rulesList.Selected()
	j := i + delta
	if i < 0 || j < 0 || j >= len(list) {
		return
	}
	if ra.writeRuleEdit(acct, eng, config.RuleEdit{Account: acct.Name, Op: config.RuleSwap, Index: min(i, j)}) == nil {
		ra.loadRules(j)
	}
}

// openRulePicker shows p over the Rules screen.
func (ra *RootApp) openRulePicker(p tview.Primitive) {
	ra.uiApp.Pages.AddPage(pageRulePicker, p, true, true)
	ra.uiApp.SetFocus(p)
}

// closeRulePicker takes the picker away and gives the editor the keys.
func (ra *RootApp) closeRulePicker() {
	ra.uiApp.Pages.RemovePage(pageRulePicker)
	ra.rulePicker, ra.ruleHeaderPicker = nil, nil
	ra.uiApp.SetFocus(ra.ruleEditor)
}

// listPicker opens a one-choice picker of items with current under the
// cursor; choose gets the item picked.
func (ra *RootApp) listPicker(title string, items []string, current string, choose func(string)) {
	ra.rulePicker = newPicker(ra.uiApp.Skin, title, items, func(item string) {
		ra.closeRulePicker()
		choose(item)
	}, ra.closeRulePicker)
	ra.rulePicker.Select(current)
	ra.openRulePicker(ra.rulePicker)
}

// pickRuleRow opens the picker of a row of the editor.
func (ra *RootApp) pickRuleRow(row formRow) {
	f := ra.ruleEditor.Form()
	switch row.Kind {
	case rowMatch:
		c := f.Conds[row.Cond]
		ra.listPicker("Match", matchLabels, matchLabels[c.Kind], func(item string) {
			c.Kind = matchKind(slices.Index(matchLabels, item))
			if c.Kind == matchHeaders && len(c.Headers) == 0 {
				c.Headers = []string{"From"}
			}
			f.Conds[row.Cond] = c
			ra.ruleEditor.SetForm(f)
		})
	case rowHeaders:
		ra.pickHeaders(f, row.Cond)
	case rowTest:
		ra.pickTestFolder()
	case rowAction:
		current := "Move"
		if f.Trash {
			current = "Trash"
		}
		ra.listPicker("Action", []string{"Move", "Trash"}, current, func(item string) {
			f.Trash = item == "Trash"
			ra.ruleEditor.SetForm(f)
		})
	case rowFolder:
		_, eng := ra.rulesAcct()
		items := ra.folderChoices(eng)
		if f.Folder != "" && eng != nil && !rules.HasFolder(eng, f.Folder) {
			items = append([]string{f.Folder + missingMark}, items...)
		}
		current := f.Folder
		if !slices.Contains(items, current) {
			current += missingMark
		}
		ra.listPicker("Move to", items, current, func(item string) {
			f.Folder = strings.TrimSuffix(item, missingMark)
			ra.ruleEditor.SetForm(f)
		})
	}
}

// missingMark follows a move: naming no folder in the folder picker.
const missingMark = " (missing)"

// folderChoices are the folders a rule can move to: every folder of the
// account (hidden ones too), with "/" between levels, sorted; never Gmail's
// All Mail.
func (ra *RootApp) folderChoices(eng msync.Account) []string {
	var all []*mail.Folder
	if fa, ok := eng.(msync.FolderAdmin); ok {
		all = fa.AllFolders()
	} else {
		all = ra.folders.Folders(ra.rulesAccount)
	}
	var names []string
	for _, f := range all {
		if f.Name != msync.GmailAllMail && !f.IsNoSelect() {
			names = append(names, slashName(f))
		}
	}
	return sortedFolders(names)
}

// pickHeaders opens the header checklist of condition i; Other… asks for a
// name.
func (ra *RootApp) pickHeaders(f ruleForm, i int) {
	names := slices.Clone(headerChoices)
	for _, h := range f.Conds[i].Headers {
		if !slices.Contains(names, h) {
			names = append(names, h)
		}
	}
	names = append(names, otherHeader)
	p := NewLabelPicker(ra.uiApp.Skin, names, f.Conds[i].Headers, func(add, remove []string) {
		ra.closeRulePicker()
		other := slices.Contains(add, otherHeader)
		var headers []string
		for _, n := range names {
			if n == otherHeader || slices.Contains(remove, n) {
				continue
			}
			if slices.Contains(f.Conds[i].Headers, n) || slices.Contains(add, n) {
				headers = append(headers, n)
			}
		}
		if len(headers) == 0 && !other {
			ra.uiApp.StatusBar.Error("Pick at least one header")
			return
		}
		f.Conds[i].Headers = headers
		ra.ruleEditor.SetForm(f)
		if other {
			ra.askHeaderName(i)
		}
	}, ra.closeRulePicker)
	p.list.SetTitle(" Headers · space toggles · enter applies ")
	ra.ruleHeaderPicker = p
	ra.openRulePicker(p)
}

// askHeaderName adds a typed header name to condition i.
func (ra *RootApp) askHeaderName(i int) {
	ra.openPrompt(false, ui.PromptConfig{
		Label: "header name",
		OnDone: func(text string, accepted bool) {
			ra.closePrompt(ra.ruleEditor)
			f := ra.ruleEditor.Form()
			name := strings.TrimSpace(text)
			if accepted && name != "" && !slices.Contains(f.Conds[i].Headers, name) {
				f.Conds[i].Headers = append(f.Conds[i].Headers, name)
			}
			if len(f.Conds[i].Headers) == 0 {
				f.Conds[i].Headers = []string{"From"} // a header condition needs one
			}
			ra.ruleEditor.SetForm(f)
		},
	})
}

// noLocalCopy is the live test's row without the local copy of the mail.
const noLocalCopy = "Test needs the local copy of the mail"

// resetRuleTest drops the test result shown (another rule is shown).
func (ra *RootApp) resetRuleTest() {
	ra.stopRuleTest()
	ra.ruleTestShown = false
	ra.ruleEditor.SetTest("test on "+ra.ruleTestFolder+": press t to test", nil)
}

// runRuleTestNow runs the live test of the rule shown (t, or Test); a newer
// run makes an older one's result go unseen.
func (ra *RootApp) runRuleTestNow() {
	ra.ruleTestSeq++
	seq := ra.ruleTestSeq
	if ra.ruleTestCancel != nil {
		ra.ruleTestCancel()
		ra.ruleTestCancel = nil
	}
	if ra.ruleEditor.empty != "" {
		return
	}
	folder := ra.ruleTestFolder
	prefix := "test on " + folder + ": "
	acct, eng := ra.rulesAcct()
	if acct == nil || eng == nil || ra.rulesRunner(acct, eng) == nil {
		ra.ruleEditor.SetTest(noLocalCopy, nil)
		return
	}
	f := ra.ruleEditor.Form()
	for _, c := range f.Conds {
		if regexError(c.Regex) != "" {
			ra.ruleEditor.SetTest(prefix+"—", nil)
			return
		}
	}
	ra.ruleEditor.SetTest(prefix+"testing…", nil)
	ra.runRuleTest(seq, f, folder)
}

// runRuleTest tests f in its place among the account's rules (at the end
// when new) on folder, off the UI goroutine.
func (ra *RootApp) runRuleTest(seq int, f ruleForm, folder string) {
	acct, eng := ra.rulesAcct()
	runner := ra.rulesRunner(acct, eng)
	if runner == nil {
		return
	}
	list := slices.Clone(accountRules(acct))
	target := ra.rulesList.Selected()
	if ra.ruleEditor.Editing() {
		target = ra.ruleIndex
	}
	if target < 0 || target >= len(list) {
		target = len(list)
		list = append(list, f.Rule())
	} else {
		list[target] = f.Rule()
	}
	compiled := rules.Compile(list)
	ctx, cancel := context.WithCancel(context.Background())
	ra.ruleTestCancel = cancel
	name := acct.Name
	go func() {
		res, err := runner.TestRule(ctx, name, folder, compiled, target, ruleTestFirst)
		ra.onUI(func() {
			if seq != ra.ruleTestSeq || ctx.Err() != nil {
				return
			}
			if err != nil {
				ra.ruleEditor.SetTest("test on "+folder+": "+err.Error(), nil)
				return
			}
			ra.ruleEditor.SetTest(testLines(res, folder))
			ra.ruleTestShown = true
			if !ra.ruleEditor.Form().Equal(f) {
				ra.ruleEditor.SetTestStale(true) // the rule changed while it ran
			}
		})
	}()
}

// ruleTestFirst is how many matched messages the live test lists.
const ruleTestFirst = 50

// testLines are the live test's header row and the lines under it.
func testLines(res rules.TestResult, folder string) (header string, lines []string) {
	header = fmt.Sprintf("test on %s: %s of %s match", folder, thousands(res.Matches), thousands(res.Units))
	for _, env := range res.First {
		subject := env.Subject
		if subject == "" {
			subject = "(no subject)"
		}
		from := ""
		if len(env.From) > 0 {
			from = env.From[0].Email
		}
		lines = append(lines, subject+"  "+from)
	}
	earlier := 0
	for _, n := range res.Earlier {
		earlier += n
	}
	if earlier > 0 {
		lines = append(lines, fmt.Sprintf("… %s taken by an earlier rule (%s)", thousands(earlier), strings.Join(res.EarlierOrder, ", ")))
	}
	if res.AlreadyThere > 0 {
		lines = append(lines, fmt.Sprintf("… %s already in %s", thousands(res.AlreadyThere), folder))
	}
	if res.NotChecked > 0 {
		lines = append(lines, fmt.Sprintf("… %s not checked: content not downloaded yet", thousands(res.NotChecked)))
	}
	return header, lines
}

// pickTestFolder opens the list of the account's folders to test on.
func (ra *RootApp) pickTestFolder() {
	var names []string
	for _, f := range ra.folders.Folders(ra.rulesAccount) {
		if f.Name != msync.GmailAllMail && !f.IsNoSelect() {
			names = append(names, f.Name)
		}
	}
	ra.listPicker("Test on", sortedFolders(names), ra.ruleTestFolder, func(item string) {
		ra.ruleTestFolder = item
		ra.runRuleTestNow()
	})
}

// stopRuleTest drops the live test that may be running.
func (ra *RootApp) stopRuleTest() {
	ra.ruleTestSeq++
	if ra.ruleTestCancel != nil {
		ra.ruleTestCancel()
		ra.ruleTestCancel = nil
	}
}

// senderRule is the new rule F makes from env: its sender's address in
// From, exactly (not inside a longer address), moved to a folder still to pick, named after the sender's domain
// (with a number when existing has that name). false: env has no sender.
func senderRule(env *mail.Envelope, existing []config.Rule) (ruleForm, bool) {
	if env == nil || len(env.From) == 0 || strings.TrimSpace(env.From[0].Email) == "" {
		return ruleForm{}, false
	}
	addr := strings.TrimSpace(env.From[0].Email)
	domain := strings.ToLower(addr[strings.LastIndex(addr, "@")+1:])
	taken := func(name string) bool {
		return slices.ContainsFunc(existing, func(r config.Rule) bool { return r.Name == name })
	}
	name := domain
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s %d", domain, n)
	}
	return ruleForm{Name: name, Conds: []condForm{{Kind: matchHeaders, Headers: []string{"From"}, Regex: "(?i)(^|[<\\s,])" + regexp.QuoteMeta(addr) + "($|[>\\s,])"}}}, true
}

// ruleFromSender is F: the Rules screen on a new rule for the sender of
// the message read or selected. false when no message is.
func (ra *RootApp) ruleFromSender() bool {
	acct := ra.manager.Active()
	var env *mail.Envelope
	if page, _ := ra.uiApp.Pages.GetFrontPage(); page == pageReader && ra.currentMsg != nil {
		env = ra.currentMsg.Envelope
	} else if _, _, _, e, ok := ra.selectedMessage(); ok {
		env = e
	}
	if acct == nil || acct.Config == nil || env == nil {
		return false
	}
	f, ok := senderRule(env, acct.Config.Rules)
	if !ok {
		ra.uiApp.StatusBar.Info("No sender address to make a rule from")
		return true
	}
	note := ""
	if o := rules.Decide(rules.Compile(acct.Config.Rules), env, nil); o.Rule != nil {
		note = "rule " + o.Rule.Name + " already takes this message"
	}
	ra.openRulesOn(f, note)
	return true
}

// openRulesOn opens the Rules screen on the active account editing f as a
// new rule, the cursor on its folder.
func (ra *RootApp) openRulesOn(f ruleForm, note string) {
	ra.showRules()
	ra.ruleIndex = -1
	ra.ruleEditor.Load(f, "new rule", true)
	ra.ruleEditor.SetNote(note)
	ra.ruleEditor.GoTo(rowFolder)
	ra.resetRuleTest()
	ra.uiApp.SetFocus(ra.ruleEditor)
	ra.refreshHints()
}
