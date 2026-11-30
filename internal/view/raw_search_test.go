package view

import (
	"strings"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
)

const newsRaw = "List-Id: <news.example>\r\nFrom: a@news.example\r\nX-Tag: [red]news[-]\r\n\r\nnews\r\n"

// rawOpen opens the raw page on raw, as H does.
func rawOpen(t *testing.T, raw string) *RootApp {
	t.Helper()
	ra, _ := rawApp(t, raw)
	sendRune(ra, 'H')
	if page := frontPage(ra); page != pageRaw {
		t.Fatalf("front page = %q, want raw", page)
	}
	return ra
}

func rawType(ra *RootApp, text string) {
	for _, r := range text {
		rawKey(ra, tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

func rawPress(ra *RootApp, k tcell.Key) { rawKey(ra, tcell.NewEventKey(k, 0, tcell.ModNone)) }

func TestRawSearch_slashHighlightsAndCounts(t *testing.T) {
	ra := rawOpen(t, newsRaw)
	rawType(ra, "/news")
	if s := ra.raw.SearchStatus(); !strings.HasPrefix(s, "/news") || !strings.Contains(s, "1/4") {
		t.Fatalf("status = %q, want /news and 1/4", s)
	}
	if text := ra.raw.text.GetText(false); !strings.Contains(text, ra.raw.matchTag()+"news") {
		t.Errorf("no match drawn in search_match:\n%s", text)
	}
}

func TestRawSearch_nMovesEscClearsThenCloses(t *testing.T) {
	ra := rawOpen(t, newsRaw)
	rawType(ra, "/news")
	rawPress(ra, tcell.KeyEnter)
	rawType(ra, "n")
	if s := ra.raw.SearchStatus(); !strings.Contains(s, "2/4") {
		t.Fatalf("after n: %q", s)
	}
	rawType(ra, "N")
	if s := ra.raw.SearchStatus(); !strings.Contains(s, "1/4") {
		t.Fatalf("after N: %q", s)
	}
	rawPress(ra, tcell.KeyEscape)
	if s := ra.raw.SearchStatus(); s != "" || frontPage(ra) != pageRaw {
		t.Fatalf("first esc: status %q, page %q; want cleared, still raw", s, frontPage(ra))
	}
	rawPress(ra, tcell.KeyEscape)
	if page := frontPage(ra); page != pageMain {
		t.Errorf("second esc: page %q, want main", page)
	}
}

func TestRawSearch_qWhileTypingIsText(t *testing.T) {
	ra := rawOpen(t, newsRaw)
	rawType(ra, "/q")
	if page := frontPage(ra); page != pageRaw {
		t.Fatalf("q closed the page while typing a search")
	}
	if s := ra.raw.SearchStatus(); !strings.HasPrefix(s, "/q") {
		t.Errorf("status = %q, want /q", s)
	}
}

func TestRawSearch_capitalMatchesCase(t *testing.T) {
	for query, want := range map[string]string{"/List": "1/1", "/list": "1/1", "/LIST": "no match"} {
		ra := rawOpen(t, newsRaw)
		rawType(ra, query)
		if s := ra.raw.SearchStatus(); !strings.Contains(s, want) {
			t.Errorf("%s: status %q, want %s", query, s, want)
		}
	}
}

func TestRawSearch_bracketsInMatchedLine(t *testing.T) {
	ra := rawOpen(t, newsRaw)
	rawType(ra, "/red")
	if rows := strings.Join(drawRaw(t, ra, 120, 10), "\n"); !strings.Contains(rows, "X-Tag: [red]news[-]") {
		t.Errorf("the matched row lost its brackets:\n%s", rows)
	}
	rawPress(ra, tcell.KeyEscape)
	if rows := strings.Join(drawRaw(t, ra, 120, 10), "\n"); !strings.Contains(rows, "X-Tag: [red]news[-]") {
		t.Errorf("after esc the row lost its brackets:\n%s", rows)
	}
}

func TestRawSearch_bigTextWaitsForPause(t *testing.T) {
	var waiting []func()
	ra, _ := rawApp(t, "Subject: big\r\n\r\n"+strings.Repeat("news line\r\n", 8000)) // ~88 KB
	ra.debounce = func(d time.Duration, fn func()) {
		if d != 150*time.Millisecond {
			t.Errorf("debounce %s, want 150ms", d)
		}
		waiting = append(waiting, fn)
	}
	ra.deliver = func(fn func()) { fn() } // the UI goroutine, at once
	sendRune(ra, 'H')
	rawType(ra, "/news")
	if s := ra.raw.SearchStatus(); s != "/news" {
		t.Fatalf("before the pause: status %q, want just /news", s)
	}
	if len(waiting) == 0 {
		t.Fatal("no search waiting for the pause")
	}
	waiting[len(waiting)-1]()
	if s := ra.raw.SearchStatus(); !strings.Contains(s, "1/8000") {
		t.Errorf("after the pause: status %q, want 1/8000", s)
	}
}

// The search that waited for the pause runs on the UI goroutine (through
// onUI), never on the timer's: it changes the screen and must redraw it.
func TestRawSearch_debouncedSearchRunsOnUI(t *testing.T) {
	var waiting, queued []func()
	ra, _ := rawApp(t, "Subject: big\r\n\r\n"+strings.Repeat("news line\r\n", 8000))
	ra.debounce = func(_ time.Duration, fn func()) { waiting = append(waiting, fn) }
	ra.deliver = func(fn func()) { queued = append(queued, fn) }
	sendRune(ra, 'H')
	rawType(ra, "/news")
	waiting[len(waiting)-1]() // the timer fires, off the UI goroutine
	if s := ra.raw.SearchStatus(); s != "/news" {
		t.Fatalf("the timer ran the search itself: status %q", s)
	}
	if len(queued) == 0 {
		t.Fatal("nothing queued for the UI goroutine")
	}
	queued[len(queued)-1]()
	if s := ra.raw.SearchStatus(); !strings.Contains(s, "1/8000") {
		t.Errorf("after the UI ran it: status %q", s)
	}
}

// A search with a great many hits (one letter on a big message) colours only
// those around the one it is on: tview lays out every colour tag on each
// draw, and 255k of them stall the screen for a second.
func TestRawSearch_manyHitsColourAWindow(t *testing.T) {
	ra, _ := rawApp(t, "Subject: big\r\n\r\n"+strings.Repeat("q q q\r\n", 20000)) // 60,000 hits
	ra.debounce = func(_ time.Duration, fn func()) { fn() }
	ra.deliver = func(fn func()) { fn() }
	sendRune(ra, 'H')
	rawType(ra, "/q")
	if s := ra.raw.SearchStatus(); !strings.Contains(s, "1/60000") {
		t.Fatalf("status %q, want every hit counted", s)
	}
	text := ra.raw.text.GetText(false)
	if n := strings.Count(text, ra.raw.matchTag()); n > maxColoured {
		t.Errorf("%d matches coloured, want at most %d", n, maxColoured)
	}
	rawPress(ra, tcell.KeyEnter)
	for range 700 {
		rawType(ra, "n")
	}
	text = ra.raw.text.GetText(false)
	if !strings.Contains(text, ra.raw.currentMatchTag()+"q") || strings.Count(text, ra.raw.matchTag()) > maxColoured {
		t.Error("after 700 n the window did not follow the current match")
	}
}
