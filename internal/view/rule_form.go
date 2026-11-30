package view

import (
	"regexp"
	"slices"

	"github.com/zhecho/m9s/internal/config"
)

// matchKind is what a rule condition looks at, as the editor offers it.
type matchKind int

const (
	matchHeaders   matchKind = iota // the headers chosen: headers + regex
	matchAnyHeader                  // every header: regex alone
	matchBody                       // the message text: body
	matchAnything                   // every header and the text: any
)

// matchLabels name the match kinds in the editor, in their order.
var matchLabels = []string{"Headers", "Any header", "Body", "Anything"}

// headerChoices are the headers the editor lists; otherHeader asks for one.
var headerChoices = []string{"From", "To", "Cc", "Reply-To", "Sender", "Subject", "List-Id", "Delivered-To", "Return-Path"}

const otherHeader = "Other…"

// condForm is one condition of a rule being edited.
type condForm struct {
	Kind    matchKind
	Headers []string // matchHeaders only
	Regex   string
}

// ruleForm is a rule being edited.
type ruleForm struct {
	Name   string
	Conds  []condForm
	Trash  bool   // delete: true; else move: Folder
	Folder string // as written in the config, or picked ("/" form)
}

// rowKind is a row of the editor.
type rowKind int

const (
	rowName rowKind = iota
	rowMatch
	rowHeaders
	rowRegex
	rowAddCond
	rowAction
	rowFolder
	rowSave
	rowCancel
	rowRun // [ Test ]
	rowTest
)

// formRow is one row; Cond is its condition, -1 for the others.
type formRow struct {
	Kind rowKind
	Cond int
}

// newCond is the condition a new rule, or "+ add condition", starts with.
func newCond() condForm { return condForm{Kind: matchHeaders, Headers: []string{"From"}} }

// newRuleForm is what n starts with.
func newRuleForm() ruleForm { return ruleForm{Conds: []condForm{newCond()}} }

// formOf is r as the editor shows it.
func formOf(r config.Rule) ruleForm {
	f := ruleForm{Name: r.Name, Trash: r.Delete, Folder: r.Move}
	for _, c := range r.When {
		switch {
		case c.Body != "":
			f.Conds = append(f.Conds, condForm{Kind: matchBody, Regex: c.Body})
		case c.Any != "":
			f.Conds = append(f.Conds, condForm{Kind: matchAnything, Regex: c.Any})
		case len(c.Headers) > 0:
			f.Conds = append(f.Conds, condForm{Kind: matchHeaders, Headers: slices.Clone(c.Headers), Regex: c.Regex})
		default:
			f.Conds = append(f.Conds, condForm{Kind: matchAnyHeader, Regex: c.Regex})
		}
	}
	return f
}

// Rule is f as the config writes it.
func (f ruleForm) Rule() config.Rule {
	r := config.Rule{Name: f.Name, Delete: f.Trash}
	if !f.Trash {
		r.Move = f.Folder
	}
	for _, c := range f.Conds {
		switch c.Kind {
		case matchHeaders:
			r.When = append(r.When, config.Condition{Headers: slices.Clone(c.Headers), Regex: c.Regex})
		case matchAnyHeader:
			r.When = append(r.When, config.Condition{Regex: c.Regex})
		case matchBody:
			r.When = append(r.When, config.Condition{Body: c.Regex})
		case matchAnything:
			r.When = append(r.When, config.Condition{Any: c.Regex})
		}
	}
	return r
}

// Rows are f's rows, top to bottom.
func (f ruleForm) Rows() []formRow {
	rows := []formRow{{rowName, -1}}
	for i, c := range f.Conds {
		rows = append(rows, formRow{rowMatch, i})
		if c.Kind == matchHeaders {
			rows = append(rows, formRow{rowHeaders, i})
		}
		rows = append(rows, formRow{rowRegex, i})
	}
	rows = append(rows, formRow{rowAddCond, -1}, formRow{rowAction, -1})
	if !f.Trash {
		rows = append(rows, formRow{rowFolder, -1})
	}
	return append(rows, formRow{rowSave, -1}, formRow{rowCancel, -1}, formRow{rowRun, -1}, formRow{rowTest, -1})
}

// AddCond adds a condition at the end.
func (f *ruleForm) AddCond() { f.Conds = append(f.Conds, newCond()) }

// RemoveCond removes condition i; false when it is the only one.
func (f *ruleForm) RemoveCond(i int) bool {
	if len(f.Conds) <= 1 || i < 0 || i >= len(f.Conds) {
		return false
	}
	f.Conds = slices.Delete(slices.Clone(f.Conds), i, i+1)
	return true
}

// clone is a copy of f sharing no slice with it.
func (f ruleForm) clone() ruleForm {
	f.Conds = slices.Clone(f.Conds)
	for i := range f.Conds {
		f.Conds[i].Headers = slices.Clone(f.Conds[i].Headers)
	}
	return f
}

// Equal reports whether f and g are the same rule.
func (f ruleForm) Equal(g ruleForm) bool {
	if f.Name != g.Name || f.Trash != g.Trash || f.Folder != g.Folder || len(f.Conds) != len(g.Conds) {
		return false
	}
	for i, c := range f.Conds {
		d := g.Conds[i]
		if c.Kind != d.Kind || c.Regex != d.Regex || !slices.Equal(c.Headers, d.Headers) {
			return false
		}
	}
	return true
}

// regexError is why s does not compile, "" when it does.
func regexError(s string) string {
	if _, err := regexp.Compile(s); err != nil {
		return err.Error()
	}
	return ""
}
