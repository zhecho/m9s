package rules

import (
	"context"
	"fmt"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// TestResult is what one rule matches in a stored folder.
type TestResult struct {
	Units        int              // messages, or conversations when Convs
	Matches      int              // units the rule under test takes
	First        []*mail.Envelope // the first matched, one per unit, in store order
	Earlier      map[string]int   // rule name → units the rule matches but that earlier rule takes
	EarlierOrder []string         // those names in rule order
	AlreadyThere int              // matched units already in the rule's folder
	NotChecked   int              // units the rule needs the content of, not downloaded yet
	Convs        bool
}

// TestRule decides every stored message of folder with rules (target is
// the index of the rule under test) as MakePlan does, but counts what
// rules[target] matches: mail already in its folder and matches of a rule
// whose folder is missing are counted, not dropped. limit caps First. It
// stops with ctx's error when ctx is done.
func (r *Runner) TestRule(ctx context.Context, account, folder string, rules []*Rule, target, limit int) (TestResult, error) {
	r.mu.Lock()
	a := r.accts[account]
	r.mu.Unlock()
	if a == nil {
		return TestResult{}, fmt.Errorf("no account %s", account)
	}
	if target < 0 || target >= len(rules) {
		return TestResult{}, fmt.Errorf("no rule %d", target+1)
	}
	acct, _ := a.config()
	envs, _, err := r.st.Page(account, folder, store.ListQuery{})
	if err != nil {
		return TestResult{}, err
	}
	rule := rules[target]
	rank := map[*Rule]int{}
	for i, rl := range rules {
		rank[rl] = i
	}
	_, threads := acct.(msync.Threads)
	res := TestResult{Earlier: map[string]int{}, Convs: threads && msync.ShowsConversations(acct, folder)}
	there := !rule.Delete && destinations(acct, []*Rule{rule})[rule] == folder

	units := map[string]bool{}
	matched := map[string]bool{}
	earlier := map[string]map[string]bool{} // rule name → units
	unchecked := map[string]bool{}
	for _, env := range envs {
		if err := ctx.Err(); err != nil {
			return TestResult{}, err
		}
		u := unitOf(env, res.Convs)
		units[u] = true
		full, own := Decide(rules, env, nil), rule.match(env, nil)
		if full.NeedRaw || own == unknown {
			if msg := r.storedMessage(account, folder, env); msg != nil {
				full, own = Decide(rules, env, msg), rule.match(env, msg)
			}
		}
		switch {
		case full.Rule == rule:
			if !matched[u] && len(res.First) < limit {
				res.First = append(res.First, env)
			}
			matched[u] = true
		case own == yes && full.Rule != nil && rank[full.Rule] < target:
			if earlier[full.Rule.Name] == nil {
				earlier[full.Rule.Name] = map[string]bool{}
			}
			earlier[full.Rule.Name][u] = true
		case own == unknown || full.NeedRaw && own == yes:
			unchecked[u] = true // undecided: a rule above needs content not downloaded
		}
	}
	res.Units, res.Matches = len(units), len(matched)
	if there {
		res.AlreadyThere = res.Matches
	}
	for _, rl := range rules[:target] {
		n := 0
		for u := range earlier[rl.Name] {
			if !matched[u] {
				n++
			}
		}
		if n > 0 && res.Earlier[rl.Name] == 0 {
			res.Earlier[rl.Name] = n
			res.EarlierOrder = append(res.EarlierOrder, rl.Name)
		}
	}
	for u := range unchecked {
		if !matched[u] {
			res.NotChecked++
		}
	}
	return res, nil
}

// HasFolder reports whether move names a folder of acct (as the server
// names it, or with "/" between levels), as the runner decides; true when
// acct cannot list its folders.
func HasFolder(acct msync.Account, move string) bool {
	rule := &Rule{Move: move}
	_, ok := destinations(acct, []*Rule{rule})[rule]
	return ok
}
