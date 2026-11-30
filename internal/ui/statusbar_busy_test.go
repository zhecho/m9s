package ui_test

import (
	"strings"
	"testing"
	"time"

	tcell "github.com/derailed/tcell/v2"
)

func TestBusy_showsNewestAndCountsOthers(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(0, time.Millisecond)
	a := sb.Begin("deleting 3 messages…")
	b := sb.Begin(`searching Gmail for "x"…`)
	if got := sb.BusyText(); got != `searching Gmail for "x"… +1` {
		t.Fatalf("busy = %q", got)
	}
	b.Done()
	if got := sb.BusyText(); got != "deleting 3 messages…" {
		t.Fatalf("busy = %q", got)
	}
	a.Set("deleting 2 of 3 messages…")
	if got := sb.BusyText(); got != "deleting 2 of 3 messages…" {
		t.Fatalf("busy = %q", got)
	}
	a.Done()
	a.Done()      // twice is harmless
	a.Set("late") // after Done: ignored
	if got := sb.BusyText(); got != "" {
		t.Fatalf("busy after done = %q", got)
	}
}

func TestBusy_hidesTasksUnderTheDelay(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(time.Hour, time.Millisecond)
	tk := sb.Begin("quick")
	if got := sb.BusyText(); got != "" {
		t.Fatalf("busy = %q, want nothing before the delay", got)
	}
	tk.Done()
}

// Only tasks past the delay count in "+N".
func TestBusy_countsOnlyVisibleOthers(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(30*time.Millisecond, time.Millisecond)
	old := sb.Begin("old")
	time.Sleep(40 * time.Millisecond)
	fresh := sb.Begin("fresh")
	if got := sb.BusyText(); got != "old" {
		t.Fatalf("busy = %q, want only the task past the delay", got)
	}
	old.Done()
	fresh.Done()
}

func TestBusy_flashDoesNotClearIt(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(0, time.Millisecond)
	tk := sb.Begin("sending…")
	sb.Info("Draft saved")
	if sb.BusyText() != "sending…" || sb.FlashText() != "Draft saved" {
		t.Fatalf("busy %q flash %q", sb.BusyText(), sb.FlashText())
	}
	tk.Done()
}

// The cell shows a spinner frame before the label, and a label too long
// for the cell is cut with "…".
func TestBusy_cellShowsSpinnerAndTruncates(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(0, time.Millisecond)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(50, 1)
	sb.SetRect(0, 0, 50, 1)
	sb.Draw(screen) // lays the cells out: the busy one is 20 wide
	tk := sb.Begin("searching Gmail for " + strings.Repeat("x", 200) + "…")
	defer tk.Done()
	sb.RenderBusy()
	got := sb.BusyCellText()
	if !strings.ContainsAny(got[:4], "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏") {
		t.Errorf("cell = %q, want a spinner frame first", got)
	}
	if !strings.HasSuffix(got, "…") || len([]rune(got)) > 20 {
		t.Errorf("cell = %q (%d runes), want it cut to fit", got, len([]rune(got)))
	}
}

// With nothing running the busy cell takes no room: the flash messages keep
// the share they had before it existed (crumbs 1 : flash 2).
func TestBusy_idleCellTakesNoRoom(t *testing.T) {
	sb := newTestStatusBar()
	sb.SetBusyTiming(0, time.Millisecond)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(90, 1)
	sb.SetRect(0, 0, 90, 1)
	draw := func() int {
		sb.RenderBusy()
		sb.Draw(screen)
		return sb.FlashWidth()
	}
	if w := draw(); w != 60 {
		t.Fatalf("idle flash width = %d, want 60", w)
	}
	tk := sb.Begin("sending…")
	if w := draw(); w >= 60 {
		t.Fatalf("busy flash width = %d, want the busy cell to take room", w)
	}
	tk.Done()
	if w := draw(); w != 60 {
		t.Fatalf("flash width after the task = %d, want 60 again", w)
	}
}
