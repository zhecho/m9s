package view

import (
	"github.com/derailed/tview"
	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/ui"
)

// RulesList is the left pane of the Rules screen: an account's rules in
// order, those switched off (their folder missing) in the error colour.
type RulesList struct {
	*tview.List
	skin  *ui.Skin
	title string
	count int
	hover func(int)
}

// NewRulesList makes the list, styled as the Folders pane.
func NewRulesList(skin *ui.Skin) *RulesList {
	l := &RulesList{List: tview.NewList(), skin: skin}
	l.ShowSecondaryText(false)
	l.SetBorder(true)
	l.SetTitleColor(skin.Color("header_fg"))
	l.SetBorderColor(skin.Color("border"))
	l.SetBackgroundColor(skin.Color("background"))
	l.SetMainTextColor(skin.Color("foreground"))
	l.SetSelectedBackgroundColor(skin.Color("selected_bg"))
	l.SetSelectedTextColor(skin.Color("selected_fg"))
	l.SetChangedFunc(func(i int, _, _ string, _ rune) {
		if l.hover != nil {
			l.hover(i)
		}
	})
	return l
}

// SetRules lists account's rules; off names those drawn as switched off.
// The cursor stays where it was when it still fits.
func (l *RulesList) SetRules(account string, rules []config.Rule, off map[string]bool) {
	cur := l.GetCurrentItem()
	hover := l.hover
	l.hover = nil // rebuilding moves the cursor; tell only the end
	l.Clear()
	for _, r := range rules {
		name := tview.Escape(r.Name)
		if off[r.Name] {
			name = "[" + l.skin.ColorName("flash_err") + "]" + name
		}
		l.AddItem(name, "", 0, nil)
	}
	l.count = len(rules)
	l.title = "Rules · " + account
	l.SetTitle(" " + tview.Escape(l.title) + " ")
	if cur >= 0 && cur < len(rules) {
		l.SetCurrentItem(cur)
	}
	l.hover = hover
}

// Title is the list's title.
func (l *RulesList) Title() string { return l.title }

// Selected is the rule under the cursor, -1 when there is none.
func (l *RulesList) Selected() int {
	if l.count == 0 {
		return -1
	}
	return l.GetCurrentItem()
}

// Select puts the cursor on rule i.
func (l *RulesList) Select(i int) {
	if i >= 0 && i < l.count {
		l.SetCurrentItem(i)
	}
}

// SetOnHover is called with the rule the cursor moves onto.
func (l *RulesList) SetOnHover(fn func(int)) { l.hover = fn }
