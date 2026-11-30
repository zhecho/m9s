package view

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/derailed/tcell/v2"
	"github.com/derailed/tview"
	"github.com/mattn/go-runewidth"
	"github.com/zhecho/m9s/internal/ui"
)

// maxColoured is the most matches a search colours, around the one it is
// on: tview lays out every colour tag on each draw.
const maxColoured = 1000

// textMatch is one hit of a / search: rune offsets in a plain row.
type textMatch struct{ line, start, end int }

// textSearch is the / search of a text view (? help, the raw page): typed
// as you go, every hit coloured, n and N to move, a line under the text
// with the count. Its owner gives it the rows and tells it where things are.
type textSearch struct {
	colors *ui.Skin
	view   *tview.TextView // the text searched and highlighted
	status *tview.TextView // the search line, under view while there is a search
	// rows are the view's rows: as plain text, and as drawn (colour tags,
	// escaped) without highlights.
	rows func() (plain, tagged []string)
	// viewWidth is the view's width, to scroll sideways to a far match.
	viewWidth func() int
	// showRow adds (true) or removes the status row under the view.
	showRow func(show bool)
	// moved says a search moved the view; matchLeads: to a match.
	moved func(matchLeads bool)
	// later runs a search: at once when nil, else when typing pauses.
	later func(run func())

	// What is typed, its hits, the one shown, and where the view was when
	// the search began.
	typing, statusShown  bool
	pending              bool // a search waits for typing to pause
	query                string
	matches              []textMatch
	current              int
	originRow, originCol int
}

// handleKey takes the search's keys and reports whether it did: / starts a
// search; while one is typed every key but the arrows and page keys goes
// into it (enter keeps it, esc drops it); n and N move between matches;
// esc clears a kept search.
func (s *textSearch) handleKey(event *tcell.EventKey) bool {
	if s.typing {
		switch event.Key() {
		case tcell.KeyEscape:
			s.cancelSearch()
		case tcell.KeyEnter:
			s.typing = false
			s.showStatus()
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if r := []rune(s.query); len(r) > 0 {
				s.query = string(r[:len(r)-1])
				s.searchSoon()
			}
		case tcell.KeyRune:
			s.query += string(event.Rune())
			s.searchSoon()
		default:
			return false // arrows and page keys still scroll
		}
		return true
	}
	switch {
	case event.Key() == tcell.KeyRune && event.Rune() == '/':
		s.originRow, s.originCol = s.view.GetScrollOffset()
		s.typing, s.query, s.matches = true, "", nil
		s.highlight()
		s.showStatus()
		return true
	case event.Key() == tcell.KeyRune && (event.Rune() == 'n' || event.Rune() == 'N') && len(s.matches) > 0:
		step := 1
		if event.Rune() == 'N' {
			step = len(s.matches) - 1
		}
		s.current = (s.current + step) % len(s.matches)
		s.highlight()
		s.scrollToMatch()
		s.showStatus()
		return true
	case event.Key() == tcell.KeyEscape && s.query != "":
		s.clearSearch()
		return true
	}
	return false
}

// searchSoon runs the search now, or when typing pauses (later).
func (s *textSearch) searchSoon() {
	if s.later == nil {
		s.search()
		return
	}
	s.pending = true
	s.showStatus() // the query as typed, before its count
	s.later(func() {
		if s.pending { // not cleared meanwhile
			s.search()
		}
	})
}

// search finds the query in every row and goes to the first match at or
// below where the search started.
func (s *textSearch) search() {
	s.pending = false
	s.findMatches()
	s.current = 0
	for i, m := range s.matches {
		if m.line >= s.originRow {
			s.current = i
			break
		}
	}
	s.highlight()
	if len(s.matches) > 0 {
		s.scrollToMatch()
	} else {
		s.view.ScrollTo(s.originRow, s.originCol)
	}
	s.showStatus()
}

// findMatches lists every hit of the query. Lower case matches any case;
// a capital letter in the query makes it match case exactly.
func (s *textSearch) findMatches() {
	s.matches = nil
	q := []rune(s.query)
	if len(q) == 0 {
		return
	}
	fold := strings.ToLower(s.query) == s.query
	lower := func(rs []rune) []rune {
		if !fold {
			return rs
		}
		out := make([]rune, len(rs))
		for i, r := range rs {
			out[i] = unicode.ToLower(r)
		}
		return out
	}
	plain, _ := s.rows()
	for li, line := range plain {
		rs := lower([]rune(line))
		for i := 0; i+len(q) <= len(rs); {
			if string(rs[i:i+len(q)]) == string(q) {
				s.matches = append(s.matches, textMatch{li, i, i + len(q)})
				i += len(q)
				continue
			}
			i++
		}
	}
}

// matchTag draws a match: the search_match colour behind it.
func (s *textSearch) matchTag() string {
	return fmt.Sprintf("[%s:%s:-]", s.colors.ColorName("background"), s.colors.ColorName("search_match"))
}

// currentMatchTag draws the match the search is on.
func (s *textSearch) currentMatchTag() string {
	return fmt.Sprintf("[%s:%s:b]", s.colors.ColorName("background"), s.colors.ColorName("accent"))
}

// highlight shows the text with every match marked. A row with a match is
// drawn from its plain text, so the highlight is exact.
func (s *textSearch) highlight() {
	row, col := s.view.GetScrollOffset()
	plain, tagged := s.rows()
	lines := append([]string(nil), tagged...)
	fg := s.colors.ColorName("foreground")
	// Only a window of matches around the current one is coloured.
	lo := max(s.current-maxColoured/2, 0)
	hi := min(lo+maxColoured, len(s.matches))
	for i := lo; i < hi; {
		li := s.matches[i].line
		rs := []rune(plain[li])
		var b strings.Builder
		at := 0
		for ; i < hi && s.matches[i].line == li; i++ {
			m := s.matches[i]
			tag := s.matchTag()
			if i == s.current {
				tag = s.currentMatchTag()
			}
			fmt.Fprintf(&b, "[%s:-:-]%s%s%s[-:-:-]", fg, tview.Escape(string(rs[at:m.start])), tag, tview.Escape(string(rs[m.start:m.end])))
			at = m.end
		}
		fmt.Fprintf(&b, "[%s:-:-]%s[-:-:-]", fg, tview.Escape(string(rs[at:])))
		lines[li] = b.String()
	}
	s.view.SetText(strings.Join(lines, "\n"))
	s.view.ScrollTo(row, col)
}

// scrollToMatch brings the current match into view, a few rows from the
// top, and sideways when it is beyond the view's right edge.
func (s *textSearch) scrollToMatch() {
	m := s.matches[s.current]
	plain, _ := s.rows()
	rs := []rune(plain[m.line])
	col := 0
	if end, w := runewidth.StringWidth(string(rs[:m.end])), s.viewWidth(); w > 0 && end > w {
		col = max(runewidth.StringWidth(string(rs[:m.start]))-w/3, 0)
	}
	s.view.ScrollTo(max(m.line-3, 0), col)
	if s.moved != nil {
		s.moved(true)
	}
}

// cancelSearch drops the search being typed and goes back to where it began.
func (s *textSearch) cancelSearch() {
	s.clearSearch()
	s.view.ScrollTo(s.originRow, s.originCol)
	if s.moved != nil {
		s.moved(false)
	}
}

// clearSearch removes the search and its highlights.
func (s *textSearch) clearSearch() {
	s.typing, s.query, s.matches, s.current, s.pending = false, "", nil, 0, false
	s.highlight()
	s.showStatus()
}

// showStatus puts the search line under the text while there is a search.
func (s *textSearch) showStatus() {
	if !s.typing && s.query == "" {
		if s.statusShown {
			s.showRow(false)
			s.statusShown = false
		}
		s.status.SetText("")
		return
	}
	if !s.statusShown {
		s.showRow(true)
		s.statusShown = true
	}
	text := "/" + tview.Escape(s.query)
	switch {
	case s.query == "", s.pending:
	case len(s.matches) == 0:
		text += fmt.Sprintf("  [%s::]no match[-:-:-]", s.colors.ColorName("flash_err"))
	default:
		text += fmt.Sprintf("  [%s::]%d/%d[-:-:-]", s.colors.ColorName("dim"), s.current+1, len(s.matches))
		if !s.typing {
			text += fmt.Sprintf("  [%s::]n/N next/previous, esc clear[-:-:-]", s.colors.ColorName("dim"))
		}
	}
	s.status.SetText(text)
}

// SearchStatus is the search line as plain text, "" when there is no search
// (for tests).
func (s *textSearch) SearchStatus() string {
	if !s.statusShown {
		return ""
	}
	return s.status.GetText(true)
}
