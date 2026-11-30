// Package rules decides which of an account's mail rules a message
// matches. It has no UI and no network: the runner feeds it what the local
// copy holds.
package rules

import (
	"regexp"
	"strings"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
)

// Rule is a compiled config.Rule.
type Rule struct {
	Name   string
	Move   string // "" when Delete
	Delete bool
	conds  []cond
}

// condKind is what a condition looks at.
type condKind int

const (
	inHeaders    condKind = iota // the listed headers
	inAllHeaders                 // every header
	inBody                       // the message text
	inAny                        // every header and the text
)

type cond struct {
	kind    condKind
	headers []string // lower case; inHeaders only
	re      *regexp.Regexp
}

// Compile turns validated config rules into rules. A regex that does not
// compile (the config check lets none through) makes its condition match
// nothing.
func Compile(cfg []config.Rule) []*Rule {
	out := make([]*Rule, 0, len(cfg))
	for _, r := range cfg {
		rule := &Rule{Name: r.Name, Move: r.Move, Delete: r.Delete}
		for _, c := range r.When {
			var cd cond
			src := c.Regex
			switch {
			case c.Body != "":
				cd.kind, src = inBody, c.Body
			case c.Any != "":
				cd.kind, src = inAny, c.Any
			case len(c.Headers) > 0:
				cd.kind = inHeaders
				for _, h := range c.Headers {
					cd.headers = append(cd.headers, strings.ToLower(strings.TrimSpace(h)))
				}
			default:
				cd.kind = inAllHeaders
			}
			re, err := regexp.Compile(src)
			if err != nil {
				re = regexp.MustCompile(`[^\s\S]`) // matches nothing
			}
			cd.re = re
			rule.conds = append(rule.conds, cd)
		}
		out = append(out, rule)
	}
	return out
}

// Outcome is what the rules say about one message.
type Outcome struct {
	Rule    *Rule // the first rule that matches; nil: none
	NeedRaw bool  // undecided: a rule (before any match) needs the downloaded message
}

// Decide tries rules top to bottom on env; msg is nil when the message is
// not downloaded. What the envelope holds is always taken from env, so a
// rule on those fields decides the same with or without the message.
func Decide(rules []*Rule, env *mail.Envelope, msg *mail.Message) Outcome {
	for _, r := range rules {
		switch r.match(env, msg) {
		case yes:
			return Outcome{Rule: r}
		case unknown:
			return Outcome{NeedRaw: true}
		}
	}
	return Outcome{}
}

// tri is a test's answer when the message may not be downloaded.
type tri int

const (
	no tri = iota
	yes
	unknown
)

// match is yes when every condition holds, no when one fails, else unknown.
func (r *Rule) match(env *mail.Envelope, msg *mail.Message) tri {
	all := yes
	for _, c := range r.conds {
		switch c.test(env, msg) {
		case no:
			return no
		case unknown:
			all = unknown
		}
	}
	return all
}
