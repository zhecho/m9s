package rules

import (
	"context"
	"fmt"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// Step is one action of a plan: Rule on Envs, or on the conversation
// ThreadID holding them.
type Step struct {
	Rule     *Rule
	Envs     []*mail.Envelope
	ThreadID string
}

// Plan is what the rules would do to a whole folder.
type Plan struct {
	Account, Folder string
	Units           int // messages, or conversations on a conversation folder
	Steps           []Step
	Counts          map[string]int // rule name → units
	Order           []*Rule        // the rules with a count, in rule order
	NotChecked      int            // units a rule would need the content of, not downloaded yet
	Off             []Off          // rules that match but cannot act, in rule order

	dest    map[*Rule]string
	noMatch []string // RulesKeys of messages no rule takes
	convs   bool
}

// Off is a rule that matches mail of the folder but cannot act on it: no
// folder of the account is named its move:. Text says so, with the folder
// it most likely means.
type Off struct {
	Rule  *Rule
	Units int
	Meant string // the folder move: most likely means; "" when none is close
	Text  string
}

// MakePlan decides every stored message of folder from the local copy
// only: one whose decision needs content not downloaded yet is counted in
// NotChecked and left alone. Rules moving to folder itself are left out.
func (r *Runner) MakePlan(name, folder string) (Plan, error) {
	r.mu.Lock()
	a := r.accts[name]
	r.mu.Unlock()
	if a == nil {
		return Plan{}, fmt.Errorf("no account %s", name)
	}
	acct, rules := a.config()
	envs, _, err := r.st.Page(name, folder, store.ListQuery{})
	if err != nil {
		return Plan{}, err
	}
	dest := destinations(acct, rules)
	rank := map[*Rule]int{}
	for i, rule := range rules {
		rank[rule] = i
	}
	ds := make([]decided, 0, len(envs))
	for _, env := range envs {
		d := decided{env: env, rank: len(rules)}
		o := r.decideStored(rules, name, folder, env)
		switch {
		case o.NeedRaw:
			d.undec = true
		case o.Rule != nil:
			d.rule, d.rank = o.Rule, rank[o.Rule]
			_, on := dest[o.Rule]
			d.held = !on
		}
		ds = append(ds, d)
	}
	_, threads := acct.(msync.Threads)
	convs := threads && msync.ShowsConversations(acct, folder)
	all, held, noMatch := plan(ds, dest, convs)
	var jobs []job
	for _, j := range all {
		if !j.rule.Delete && j.dest == folder {
			continue // its rule's mail is where it belongs: nothing to do
		}
		jobs = append(jobs, j)
	}
	p := Plan{Account: name, Folder: folder, Counts: map[string]int{}, dest: dest, noMatch: noMatch, convs: convs}
	units := map[string]bool{}
	undecided := map[string]bool{}
	for _, d := range ds {
		u := unitOf(d.env, convs)
		units[u] = true
		if d.undec {
			undecided[u] = true
		}
	}
	p.Units, p.NotChecked = len(units), len(undecided)
	for _, j := range jobs {
		p.Steps = append(p.Steps, Step{Rule: j.rule, Envs: j.envs, ThreadID: j.thread})
		p.Counts[j.rule.Name]++
	}
	for _, rule := range rules {
		if p.Counts[rule.Name] > 0 {
			p.Order = append(p.Order, rule)
		}
	}
	p.Off = offRules(acct, rules, held, convs)
	return p, nil
}

// unitOf is what a plan counts env as: its conversation, or itself.
func unitOf(env *mail.Envelope, convs bool) string {
	if convs && env.ThreadID != "" {
		return "t:" + env.ThreadID
	}
	return "m:" + env.ID
}

// Apply carries out p, telling progress as each step is done. failed holds
// the first envelope id of each step that failed, with why. On the Inbox
// the messages acted on and those no rule takes are recorded as seen.
func (r *Runner) Apply(ctx context.Context, p Plan, progress func(int)) map[string]error {
	r.mu.Lock()
	a := r.accts[p.Account]
	r.mu.Unlock()
	failed := map[string]error{}
	if a == nil {
		return failed
	}
	a.runMu.Lock() // not while an automatic run acts on the same mail
	defer a.runMu.Unlock()
	acct, _ := a.config()
	jobs := make([]job, len(p.Steps))
	for i, s := range p.Steps {
		jobs[i] = job{rule: s.Rule, dest: p.dest[s.Rule], envs: s.Envs, thread: s.ThreadID}
	}
	th, _ := acct.(msync.Threads)
	errs := r.run(ctx, acct, th, p.convs, jobs, p.Folder, progress)
	var seen []string
	for i, j := range jobs {
		if err, bad := errs[i]; bad {
			failed[j.envs[0].ID] = err
			continue
		}
		seen = append(seen, keysOf(j.envs)...)
		to := j.dest
		if j.rule.Delete {
			to = "Trash"
		}
		from := ""
		if len(j.envs[0].From) > 0 {
			from = j.envs[0].From[0].Email
		}
		r.log(fmt.Sprintf("[%s] rule %s: moved %q from %s to %s", a.name, j.rule.Name, j.envs[0].Subject, from, to))
	}
	if p.Folder == inbox {
		_ = r.st.MarkRulesSeen(a.name, append(seen, p.noMatch...))
	}
	return failed
}

// offRules counts the held jobs per rule and words each: "rule voda
// matches 11 conversations, but there is no folder "Bills" (did you mean
// "bills"?)".
func offRules(acct msync.Account, rules []*Rule, held []job, convs bool) []Off {
	units := map[*Rule]int{}
	for _, j := range held {
		units[j.rule]++
	}
	var out []Off
	for _, rule := range rules {
		n := units[rule]
		if n == 0 {
			continue
		}
		noun := "message"
		if convs {
			noun = "conversation"
		}
		if n != 1 {
			noun += "s"
		}
		text := fmt.Sprintf("rule %s matches %d %s, but there is no folder %q", rule.Name, n, noun, rule.Move)
		meant := SuggestFolder(acct, rule.Move)
		if meant != "" {
			text += fmt.Sprintf(" (did you mean %q?)", meant)
		}
		out = append(out, Off{Rule: rule, Units: n, Meant: meant, Text: text})
	}
	return out
}
