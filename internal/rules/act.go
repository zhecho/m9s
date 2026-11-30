package rules

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zhecho/m9s/internal/mail"
	"github.com/zhecho/m9s/internal/store"
	msync "github.com/zhecho/m9s/internal/sync"
)

// job is one action: a rule on one message, or on one conversation
// (thread set) holding the messages envs.
type job struct {
	rule   *Rule
	dest   string // the folder name; the trash for a delete
	envs   []*mail.Envelope
	thread string
}

// plan turns decided candidates into jobs and the keys of those that need
// nothing (no rule matched). Held ones (their rule's folder is missing) are
// returned as held, to be reported; neither they nor undecided ones are
// acted on or marked seen: they are looked at again next time. On
// conversations the earliest rule any message of a conversation matches
// takes the whole conversation.
func plan(ds []decided, dest map[*Rule]string, conversations bool) (jobs, held []job, noMatch []string) {
	if !conversations {
		for _, d := range ds {
			switch {
			case d.undec:
			case d.held:
				held = append(held, job{rule: d.rule, envs: []*mail.Envelope{d.env}})
			case d.rule == nil:
				noMatch = append(noMatch, store.RulesKeys(d.env)...)
			default:
				jobs = append(jobs, job{rule: d.rule, dest: dest[d.rule], envs: []*mail.Envelope{d.env}})
			}
		}
		return jobs, held, noMatch
	}
	var order []string
	groups := map[string][]decided{}
	for i, d := range ds {
		key := d.env.ThreadID
		if key == "" {
			key = fmt.Sprintf("\x00%d", i) // a message of its own
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], d)
	}
	for _, key := range order {
		g := groups[key]
		best := -1
		for i, d := range g {
			if d.undec {
				best = -2 // a message not read could match an earlier rule: wait
				break
			}
			if d.rule != nil && (best < 0 || d.rank < g[best].rank) {
				best = i
			}
		}
		switch {
		case best == -2:
		case best == -1:
			for _, d := range g {
				noMatch = append(noMatch, store.RulesKeys(d.env)...)
			}
		case g[best].held:
			j := job{rule: g[best].rule, thread: g[best].env.ThreadID}
			for _, d := range g {
				j.envs = append(j.envs, d.env)
			}
			held = append(held, j)
		default:
			j := job{rule: g[best].rule, dest: dest[g[best].rule], thread: g[best].env.ThreadID}
			for _, d := range g {
				j.envs = append(j.envs, d.env)
			}
			jobs = append(jobs, j)
		}
	}
	return jobs, held, noMatch
}

// act carries out the decisions: moves first, then deletes, in as few
// requests as the account allows. It returns the summary to show.
func (r *Runner) act(ctx context.Context, a *account, acct msync.Account, rules []*Rule, dest map[*Rule]string, ds []decided) string {
	th, threads := acct.(msync.Threads)
	conversations := threads && msync.ShowsConversations(acct, inbox)
	jobs, _, noMatch := plan(ds, dest, conversations) // held ones were warned about
	_ = r.st.MarkRulesSeen(a.name, noMatch)
	if len(jobs) == 0 {
		return ""
	}
	done := func() {}
	if r.h.Acting != nil {
		done = r.h.Acting(a.name, len(jobs))
	}
	defer done()
	failed := r.run(ctx, acct, th, conversations, jobs, inbox, func(int) {})
	moved, trashed := 0, 0
	var seen []string
	failures := map[string]int{}
	var why = map[string]error{}
	for i, j := range jobs {
		if err, bad := failed[i]; bad {
			failures[j.rule.Name] += len(j.envs)
			if why[j.rule.Name] == nil {
				why[j.rule.Name] = err
			}
			continue
		}
		seen = append(seen, keysOf(j.envs)...)
		to := j.dest
		if j.rule.Delete {
			trashed++
			to = "Trash"
		} else {
			moved++
		}
		env := j.envs[0]
		from := ""
		if len(env.From) > 0 {
			from = env.From[0].Email
		}
		r.log(fmt.Sprintf("[%s] rule %s: moved %q from %s to %s", a.name, j.rule.Name, env.Subject, from, to))
	}
	_ = r.st.MarkRulesSeen(a.name, seen)
	for _, rule := range rules {
		if n := failures[rule.Name]; n > 0 {
			r.log(fmt.Sprintf("[%s] rule %s: could not move %d messages: %v", a.name, rule.Name, n, why[rule.Name]))
		}
	}
	return summary(moved, trashed)
}

// summary is "Rules: 3 moved, 1 to Trash" without a zero part; "" when
// nothing was done.
func summary(moved, trashed int) string {
	var parts []string
	if moved > 0 {
		parts = append(parts, fmt.Sprintf("%d moved", moved))
	}
	if trashed > 0 {
		parts = append(parts, fmt.Sprintf("%d to Trash", trashed))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Rules: " + strings.Join(parts, ", ")
}

// errNoMove means the account cannot move mail to other folders.
var errNoMove = errors.New("this account cannot move mail")

// run carries out jobs and returns the failed ones by index, with why.
// folder is where the mail is now; progress is told as each job is done.
func (r *Runner) run(ctx context.Context, acct msync.Account, th msync.Threads, conversations bool, jobs []job,
	folder string, progress func(int)) map[int]error {
	failed := map[int]error{}
	mv, canMove := acct.(msync.Mover)
	var trashThreads []int // jobs: whole conversations to the trash
	var trashIDs []int     // jobs: single messages to the trash
	for i, j := range jobs {
		if j.rule.Delete {
			if conversations && j.thread != "" {
				trashThreads = append(trashThreads, i)
			} else {
				trashIDs = append(trashIDs, i)
			}
			continue
		}
		var err error
		switch {
		case conversations && j.thread != "":
			err = th.ModifyThread(ctx, j.thread, []string{j.dest}, []string{folder})
		case !canMove:
			err = errNoMove
		default:
			err = mv.Move(ctx, folder, j.envs[0].ID, j.dest)
		}
		if err != nil {
			failed[i] = err
		}
		progress(1)
	}
	if len(trashThreads) > 0 {
		if bulk, ok := acct.(msync.BulkThreadTrasher); ok {
			tids := make([]string, len(trashThreads))
			for k, i := range trashThreads {
				tids[k] = jobs[i].thread
			}
			errs := bulk.TrashThreadsMany(ctx, tids, progress)
			for _, i := range trashThreads {
				if err, bad := errs[jobs[i].thread]; bad {
					failed[i] = err
				}
			}
		} else {
			for _, i := range trashThreads {
				if err := th.TrashThread(ctx, jobs[i].thread); err != nil {
					failed[i] = err
				}
				progress(1)
			}
		}
	}
	if len(trashIDs) > 0 {
		if bulk, ok := acct.(msync.BulkTrasher); ok {
			ids := make([]string, len(trashIDs))
			for k, i := range trashIDs {
				ids[k] = jobs[i].envs[0].ID
			}
			errs := bulk.MoveToTrashMany(ctx, folder, ids, progress)
			for _, i := range trashIDs {
				if err, bad := errs[jobs[i].envs[0].ID]; bad {
					failed[i] = err
				}
			}
		} else {
			for _, i := range trashIDs {
				if err := acct.MoveToTrash(ctx, folder, jobs[i].envs[0].ID); err != nil {
					failed[i] = err
				}
				progress(1)
			}
		}
	}
	return failed
}
