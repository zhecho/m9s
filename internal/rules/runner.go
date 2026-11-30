package rules

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// inbox is the folder rules sort as mail arrives.
const inbox = "INBOX"

// Hooks tell the UI what the runner does; any of them may be nil.
type Hooks struct {
	Log     func(line string)                  // one per action, and per failure
	Warn    func(text string)                  // a rule switched off (once per rule)
	Acting  func(account string, n int) func() // while it acts on n messages; returns done
	Summary func(account, text string)         // "Rules: 3 moved, 1 to Trash"
}

// Runner sorts each account's new Inbox mail by its rules, from the local
// copy: what arrived after the baseline and was not seen yet.
type Runner struct {
	st *store.Store
	h  Hooks

	mu    sync.Mutex
	accts map[string]*account
	ctx   context.Context // set by Start
}

// account is one account's state. Locks: Runner.mu (the map, running) is
// never held while taking another; cfgMu only guards acct and rules, held
// for a moment, so the UI may ask at any time; runMu is one run at a time
// (and warned). No hook that may wait for the UI is called with runMu held.
type account struct {
	name string
	kick chan struct{} // buffered(1)

	cfgMu sync.Mutex
	acct  msync.Account
	rules []*Rule

	runMu  sync.Mutex
	warned map[string]bool

	running bool // its loop is started (guarded by Runner.mu)
}

// config is the account and its rules now.
func (a *account) config() (msync.Account, []*Rule) {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return a.acct, a.rules
}

// NewRunner makes a runner over the local copy st.
func NewRunner(st *store.Store, h Hooks) *Runner {
	return &Runner{st: st, h: h, accts: map[string]*account{}}
}

// SetAccount gives the runner an account and its rules. Accounts without
// rules are given too: their Inbox mail keeps being recorded, so rules
// added later never sort what came before them.
func (r *Runner) SetAccount(name string, acct msync.Account, rules []*Rule) {
	r.mu.Lock()
	a := r.accts[name]
	if a == nil {
		a = &account{name: name, kick: make(chan struct{}, 1), warned: map[string]bool{}}
		r.accts[name] = a
	}
	start := r.ctx != nil && !a.running
	if start {
		a.running = true
	}
	ctx := r.ctx
	r.mu.Unlock()
	a.cfgMu.Lock()
	a.acct, a.rules = acct, rules
	a.cfgMu.Unlock()
	if start {
		go r.loop(ctx, a)
		kickChan(a.kick)
	}
}

// Kick asks for a run of account soon; kicks while one waits are one.
func (r *Runner) Kick(name string) {
	r.mu.Lock()
	a := r.accts[name]
	r.mu.Unlock()
	if a != nil {
		kickChan(a.kick)
	}
}

func kickChan(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Start runs every account's loop until ctx ends, each once at once (the
// catch-up on mail that came while m9s was closed).
func (r *Runner) Start(ctx context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ctx = ctx
	for _, a := range r.accts {
		if !a.running {
			a.running = true
			go r.loop(ctx, a)
			kickChan(a.kick)
		}
	}
}

func (r *Runner) loop(ctx context.Context, a *account) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.kick:
			r.runOnce(ctx, a.name)
		}
	}
}

// RulesMovingTo names the rules of account whose move: is folder (its name
// as the account lists it, or with "/" between levels).
func (r *Runner) RulesMovingTo(name, folder string) []string {
	r.mu.Lock()
	a := r.accts[name]
	r.mu.Unlock()
	if a == nil {
		return nil
	}
	acct, rules := a.config()
	slash := folder
	if fa, ok := acct.(msync.FolderAdmin); ok {
		for _, f := range fa.AllFolders() {
			if f.Delimiter != "" && f.Delimiter != "/" {
				slash = strings.ReplaceAll(folder, f.Delimiter, "/")
				break
			}
		}
	}
	var out []string
	for _, rule := range rules {
		if rule.Move != "" && (rule.Move == folder || rule.Move == slash) {
			out = append(out, rule.Name)
		}
	}
	return out
}

// destinations maps each move: of rules to the account's folder name; a
// rule missing from it is off (its folder is not on the server).
func destinations(acct msync.Account, rules []*Rule) map[*Rule]string {
	out := map[*Rule]string{}
	fa, ok := acct.(msync.FolderAdmin)
	var all []*mail.Folder
	if ok {
		all = fa.AllFolders()
	}
	for _, rule := range rules {
		if rule.Delete {
			out[rule] = acct.TrashFolderName()
			continue
		}
		if !ok {
			out[rule] = rule.Move // nothing to check against
			continue
		}
		for _, f := range all {
			if f.Name == rule.Move || slashName(f) == rule.Move {
				out[rule] = f.Name
				break
			}
		}
	}
	return out
}

// SuggestFolder is the folder of acct that move most likely means when no
// folder is named move: the same name in another case ("SofiskaVoda" for
// "Sofiskavoda"), or failing that the one folder whose last level is.
// "" when there is none.
func SuggestFolder(acct msync.Account, move string) string {
	fa, ok := acct.(msync.FolderAdmin)
	if !ok {
		return ""
	}
	all := fa.AllFolders()
	for _, f := range all {
		if strings.EqualFold(slashName(f), move) {
			return slashName(f)
		}
	}
	last := move[strings.LastIndex(move, "/")+1:]
	var found []string
	for _, f := range all {
		name := slashName(f)
		if strings.EqualFold(name[strings.LastIndex(name, "/")+1:], last) {
			found = append(found, name)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

// slashName is a folder name with "/" between levels.
func slashName(f *mail.Folder) string {
	if f.Delimiter == "" || f.Delimiter == "/" {
		return f.Name
	}
	return strings.ReplaceAll(f.Name, f.Delimiter, "/")
}

// decided is a candidate with the rule that takes it (nil: none) and the
// rule's position (len(rules) for none), or held: an off rule takes it.
type decided struct {
	env   *mail.Envelope
	rule  *Rule
	rank  int
	held  bool
	undec bool // its message could not be read
}

// runOnce sorts account's new Inbox mail once. The Warn and Summary hooks
// (which may wait for the UI) are called after the run, with nothing held.
func (r *Runner) runOnce(ctx context.Context, name string) {
	r.mu.Lock()
	a := r.accts[name]
	r.mu.Unlock()
	if a == nil {
		return
	}
	warns, summary := r.sortNew(ctx, a)
	for _, w := range warns {
		r.warn(w)
	}
	if summary != "" && r.h.Summary != nil {
		r.h.Summary(name, summary)
	}
}

// sortNew is runOnce under the account's run lock: it returns the warnings
// and the summary to show.
func (r *Runner) sortNew(ctx context.Context, a *account) (warns []string, summary string) {
	a.runMu.Lock()
	defer a.runMu.Unlock()
	name := a.name
	acct, rules := a.config()
	if _, ok, err := r.st.TakeRulesBaseline(name); !ok || err != nil {
		return nil, ""
	}
	if fa, ok := acct.(msync.FolderAdmin); ok && len(fa.AllFolders()) == 0 {
		return nil, "" // the folders are not known yet: kicked again once they are
	}
	cands, err := r.st.RulesCandidates(name)
	if err != nil || len(cands) == 0 {
		return nil, ""
	}
	if len(rules) == 0 {
		_ = r.st.MarkRulesSeen(name, keysOf(cands))
		return nil, ""
	}
	dest := destinations(acct, rules)
	rank := map[*Rule]int{}
	for i, rule := range rules {
		rank[rule] = i
	}
	var ds []decided
	fetchFailed := 0
	for _, env := range cands {
		if ctx.Err() != nil {
			return warns, ""
		}
		d := decided{env: env, rank: len(rules)}
		o := r.decideStored(rules, name, inbox, env)
		if o.NeedRaw {
			msg, err := acct.FetchBody(ctx, inbox, env.ID)
			if err != nil || msg == nil {
				d.undec = true
				fetchFailed++
				ds = append(ds, d)
				continue
			}
			if msg.Envelope == nil {
				msg.Envelope = env
			}
			o = Decide(rules, env, msg)
		}
		if o.Rule != nil {
			d.rule, d.rank = o.Rule, rank[o.Rule]
			if _, on := dest[o.Rule]; !on {
				d.held = true
				if !a.warned[o.Rule.Name] {
					a.warned[o.Rule.Name] = true
					text := fmt.Sprintf("rule %s off: no folder %s on %s", o.Rule.Name, o.Rule.Move, name)
					if meant := SuggestFolder(acct, o.Rule.Move); meant != "" {
						text += " (did you mean " + meant + "?)"
					}
					warns = append(warns, text)
				}
			}
		}
		ds = append(ds, d)
	}
	if fetchFailed > 0 {
		r.log(fmt.Sprintf("[%s] rules: %d messages not checked: their content could not be downloaded", name, fetchFailed))
	}
	return warns, r.act(ctx, a, acct, rules, dest, ds)
}

// decideStored decides env from its envelope, and only when a rule needs
// more, from the message stored in the local copy.
func (r *Runner) decideStored(rules []*Rule, account, folder string, env *mail.Envelope) Outcome {
	o := Decide(rules, env, nil)
	if !o.NeedRaw {
		return o
	}
	if msg := r.storedMessage(account, folder, env); msg != nil {
		return Decide(rules, env, msg)
	}
	return o
}

// storedMessage is env's downloaded message from the local copy, nil when
// it is not there.
func (r *Runner) storedMessage(account, folder string, env *mail.Envelope) *mail.Message {
	raw, ok := r.st.Body(account, folder, env.ID) // falls back to the shared copy (Gmail, Microsoft)
	if !ok {
		return nil
	}
	return mail.ParseMessage(env, raw)
}

// keysOf are the keys envs are recorded as seen under.
func keysOf(envs []*mail.Envelope) []string {
	var out []string
	for _, env := range envs {
		out = append(out, store.RulesKeys(env)...)
	}
	return out
}

func (r *Runner) log(line string) {
	if r.h.Log != nil {
		r.h.Log(line)
	}
}

func (r *Runner) warn(text string) {
	if r.h.Warn != nil {
		r.h.Warn(text)
	}
}
