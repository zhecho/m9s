package view

import (
	"context"
	"fmt"
	"strings"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/rules"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
	"github.com/zhecho/m9s/internal/ui"
)

// rulesRunner returns the rules runner with acct's account and rules given
// to it; nil without a local copy (the rules work from it).
func (ra *RootApp) rulesRunner(acct *mail.Account, eng msync.Account) *rules.Runner {
	if ra.store == nil {
		return nil
	}
	if ra.rules == nil {
		ra.rules = rules.NewRunner(ra.store, ra.rulesHooks())
	}
	var cfg []config.Rule
	if acct.Config != nil {
		cfg = acct.Config.Rules
	}
	ra.rules.SetAccount(acct.Name, eng, rules.Compile(cfg))
	return ra.rules
}

// runRules handles r in the Folders pane and :rules: it works out what the
// rules would do to every stored message of f, shows it, and on Apply does
// it as a bulk action.
func (ra *RootApp) runRules(f *mail.Folder) {
	acct := ra.manager.Active()
	if acct == nil || f == nil {
		return
	}
	if f.Name == msync.GmailAllMail {
		ra.uiApp.StatusBar.Info("Rules can't run on All Mail")
		return
	}
	eng, ok := ra.engines[acct.Name]
	if !ok {
		return
	}
	runner := ra.rulesRunner(acct, eng)
	if runner == nil {
		ra.uiApp.StatusBar.Info("Rules need the local copy of the mail")
		return
	}
	name := slashName(f)
	t := ra.task("checking rules…")
	go func() {
		defer t.Done()
		p, err := runner.MakePlan(acct.Name, f.Name)
		t.Done()
		ra.onUI(func() {
			switch {
			case err != nil:
				ra.uiApp.StatusBar.Error("Rules: " + err.Error())
			case len(p.Steps) == 0 && len(p.Off) == 0:
				ra.uiApp.StatusBar.Info("No rule matches in " + name)
			case len(p.Steps) == 0:
				ra.reportOffRules(p.Off)
			default:
				for _, o := range p.Off {
					ui.AppLog.Warn("%s", ra.logText(o.Text))
				}
				ra.confirmRules(acct, eng, f, name, runner, p)
			}
		})
	}()
}

// planText is the question the rules dialog asks.
func planText(name string, p rules.Plan, convs bool) string {
	unit := func(n int) string {
		noun := "message"
		if convs {
			noun = "conversation"
		}
		if n != 1 {
			noun += "s"
		}
		return thousands(n) + " " + noun
	}
	lines := []string{fmt.Sprintf("Apply rules to %s (%s)?", name, unit(p.Units))}
	for _, r := range p.Order {
		to := r.Move
		if r.Delete {
			to = "Trash"
		}
		lines = append(lines, fmt.Sprintf("  %s → %s  %s", r.Name, to, thousands(p.Counts[r.Name])))
	}
	for _, o := range p.Off {
		line := fmt.Sprintf("  %s → no folder %q  %s not moved", o.Rule.Name, o.Rule.Move, thousands(o.Units))
		if o.Meant != "" {
			line += fmt.Sprintf(" (did you mean %q?)", o.Meant)
		}
		lines = append(lines, line)
	}
	if p.NotChecked > 0 {
		lines = append(lines, fmt.Sprintf("  %s not checked: content not downloaded yet", thousands(p.NotChecked)))
	}
	return strings.Join(lines, "\n")
}

// reportOffRules says, when nothing else would be done, which rules match
// but cannot act because their folder is missing, instead of "No rule
// matches". Each is logged; the status row shows the one, or how many.
func (ra *RootApp) reportOffRules(off []rules.Off) {
	if len(off) == 1 {
		ra.uiApp.StatusBar.Error(off[0].Text)
		return
	}
	for _, o := range off {
		ui.AppLog.Warn("%s", ra.logText(o.Text))
	}
	ra.uiApp.StatusBar.Error(fmt.Sprintf("%d rules match but their folders are missing: see the log (l)", len(off)))
}

// confirmRules shows the plan and, on Apply, carries it out.
func (ra *RootApp) confirmRules(acct *mail.Account, eng msync.Account, f *mail.Folder, name string, runner *rules.Runner, p rules.Plan) {
	convs := ra.conversationRows(acct.Name, f.Name)
	if _, threads := eng.(msync.Threads); !threads {
		convs = false
	}
	ra.showDeleteDialog(planText(name, p, convs),
		[]ui.DialogButton{{Label: "Apply"}, {Label: "Cancel"}},
		1, // Cancel: a stray Enter must not sort a whole folder
		func(label string) {
			if label != "Apply" {
				return
			}
			envs := make([]*mail.Envelope, len(p.Steps)) // one per step: what the count counts
			deletes := map[string]bool{}
			for i, s := range p.Steps {
				envs[i] = s.Envs[0]
				deletes[s.Envs[0].ID] = s.Rule.Delete
			}
			moved, trashed := 0, 0
			ra.runOnMarked("rules", acct, eng, f, envs,
				func(int) string {
					if text := rulesSummary(moved, trashed); text != "" {
						return text
					}
					return "Rules: nothing done"
				},
				func(ctx context.Context, _ []*mail.Envelope, progress func(int)) map[string]error {
					failed := runner.Apply(ctx, p, progress)
					for id, del := range deletes {
						if _, bad := failed[id]; bad {
							continue
						}
						if del {
							trashed++
						} else {
							moved++
						}
					}
					return failed
				}, nil, false)
		})
}

// rulesSummary is "Rules: 3 moved, 1 to Trash" without a zero part.
func rulesSummary(moved, trashed int) string {
	var parts []string
	if moved > 0 {
		parts = append(parts, fmt.Sprintf("%s moved", thousands(moved)))
	}
	if trashed > 0 {
		parts = append(parts, fmt.Sprintf("%s to Trash", thousands(trashed)))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Rules: " + strings.Join(parts, ", ")
}

// startRules makes the rules runner over st for every account and starts
// it: new INBOX rows kick a run, and each account runs once at once (mail
// that came while m9s was closed).
func (ra *RootApp) startRules(st *store.Store) {
	ra.rules = rules.NewRunner(st, ra.rulesHooks())
	for _, acct := range ra.manager.All() {
		eng, ok := ra.engines[acct.Name]
		if !ok {
			continue
		}
		var cfg []config.Rule
		if acct.Config != nil {
			cfg = acct.Config.Rules
		}
		ra.rules.SetAccount(acct.Name, eng, rules.Compile(cfg))
	}
	runner := ra.rules
	st.SetOnAdded(func(account, folder string) {
		if folder == "INBOX" {
			runner.Kick(account)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	ra.rulesCancel = cancel
	runner.Start(ctx)
}

// stopRules ends the rules runner's work.
func (ra *RootApp) stopRules() {
	if ra.rulesCancel != nil {
		ra.rulesCancel()
	}
}

// rulesNotice is the warning after a folder that rules move to was renamed
// or deleted, "" when no rule moves there.
func (ra *RootApp) rulesNotice(account string, f *mail.Folder) string {
	if ra.rules == nil {
		return ""
	}
	names := ra.rules.RulesMovingTo(account, f.Name)
	if len(names) == 0 {
		return ""
	}
	return "rules " + strings.Join(names, ", ") + " still move to " + slashName(f) + " — update them with :config"
}

// rulesHooks tell the UI what the automatic runs do.
func (ra *RootApp) rulesHooks() rules.Hooks {
	return rules.Hooks{
		Log: func(line string) { ui.AppLog.Info("%s", line) },
		Warn: func(text string) {
			ra.onUI(func() { ra.uiApp.StatusBar.Error(text) }) // also logs
		},
		Acting: func(_ string, n int) func() {
			t := ra.task(fmt.Sprintf("rules: moving %d…", n))
			return t.Done
		},
		Summary: func(account, text string) {
			ra.onUI(func() {
				ra.uiApp.StatusBar.Info(text)
				if ra.isActiveAccount(account) && ra.currentFolder != nil {
					go ra.loadEnvelopes(ra.manager.Active(), ra.currentFolder) // mail left the list
				}
			})
		},
	}
}
