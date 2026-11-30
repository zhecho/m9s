package ui

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/derailed/tview"
)

// Timing of the busy cell: a task shows once it has run busyDelay, so
// quick local work does not flicker the bar; the spinner turns every
// busyTick while a task runs.
const (
	busyDelay = 300 * time.Millisecond
	busyTick  = 150 * time.Millisecond
)

var busyFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// busyState is the status bar's running tasks (guarded by mu).
type busyState struct {
	mu      sync.Mutex
	tasks   []*Task // in start order
	ticking bool    // the spinner goroutine runs
	frame   int
	delay   time.Duration
	tick    time.Duration
	timed   bool // SetBusyTiming was called
}

// Task is work the user started, shown in the busy cell from Begin to
// Done. Its methods are safe from any goroutine.
type Task struct {
	sb    *StatusBar
	label string
	start time.Time
	done  bool
}

// SetBusyTiming replaces how long a task runs before it shows and how
// often the spinner turns (tests).
func (sb *StatusBar) SetBusyTiming(delay, tick time.Duration) {
	sb.busy.mu.Lock()
	defer sb.busy.mu.Unlock()
	sb.busy.delay, sb.busy.tick, sb.busy.timed = delay, tick, true
}

func (b *busyState) timing() (delay, tick time.Duration) {
	if !b.timed {
		return busyDelay, busyTick
	}
	return b.delay, b.tick
}

// Begin shows label in the busy cell until the task's Done.
func (sb *StatusBar) Begin(label string) *Task {
	t := &Task{sb: sb, label: label, start: time.Now()}
	b := &sb.busy
	b.mu.Lock()
	b.tasks = append(b.tasks, t)
	start := !b.ticking
	b.ticking = true
	b.mu.Unlock()
	if start {
		go sb.spin()
	}
	return t
}

// Set changes the task's label; after Done it does nothing.
func (t *Task) Set(label string) {
	b := &t.sb.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	if !t.done {
		t.label = label
	}
}

// Done ends the task; calling it again does nothing.
func (t *Task) Done() {
	b := &t.sb.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	if t.done {
		return
	}
	t.done = true
	b.tasks = slices.DeleteFunc(b.tasks, func(x *Task) bool { return x == t })
}

// spin turns the spinner and redraws the cell while tasks run, then
// clears it once and stops. It never runs on the caller of Begin or Done,
// so they never wait for the UI.
func (sb *StatusBar) spin() {
	b := &sb.busy
	for {
		b.mu.Lock()
		_, tick := b.timing()
		b.mu.Unlock()
		time.Sleep(tick)
		b.mu.Lock()
		b.frame++
		idle := len(b.tasks) == 0
		if idle {
			b.ticking = false
		}
		b.mu.Unlock()
		if sb.app != nil {
			sb.app.QueueUpdateDraw(sb.renderBusy)
		}
		if idle {
			return
		}
	}
}

// BusyText is what the busy cell says now, without the spinner: the
// newest task past the delay, then " +N" for the others past it; "" when
// none is.
func (sb *StatusBar) BusyText() string {
	text, _ := sb.busyText()
	return text
}

func (sb *StatusBar) busyText() (text string, frame int) {
	b := &sb.busy
	b.mu.Lock()
	defer b.mu.Unlock()
	delay, _ := b.timing()
	var shown []*Task
	for _, t := range b.tasks {
		if time.Since(t.start) >= delay {
			shown = append(shown, t)
		}
	}
	if len(shown) == 0 {
		return "", b.frame
	}
	text = shown[len(shown)-1].label
	if n := len(shown) - 1; n > 0 {
		text += fmt.Sprintf(" +%d", n)
	}
	return text, b.frame
}

// busyShare is the busy cell's share of the bar while a task runs
// (crumbs 1 : busy 2 : flash 2); idle it takes none, so the flash messages
// keep the room they had before it.
const busyShare = 2

// renderBusy draws the busy cell: a spinner frame and BusyText, cut with
// "…" to the cell's width. UI goroutine only.
func (sb *StatusBar) renderBusy() {
	text, frame := sb.busyText()
	if text == "" {
		sb.busyCell.SetText("")
		sb.ResizeItem(sb.busyCell, 0, 0)
		return
	}
	sb.ResizeItem(sb.busyCell, 0, busyShare)
	line := []rune(string(busyFrames[frame%len(busyFrames)]) + " " + text)
	_, _, bar, _ := sb.GetInnerRect()
	if w := bar * busyShare / (1 + busyShare + 2); w > 1 && len(line) > w { // the width it gets laid out with
		line = append(line[:w-1], '…')
	}
	sb.busyCell.SetText(fmt.Sprintf("[%s::]%s[-:-:-]", sb.skin.Colors["flash_ok"], tview.Escape(string(line))))
}
