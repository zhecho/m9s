//go:build unix

package cmd

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/instance"
)

// A dump holds the screen's state and every goroutine's stack.
func TestWriteDump_screenAndGoroutines(t *testing.T) {
	dir := t.TempDir()
	setDumpState(func() string { return "focus:         mail list\n" })
	t.Cleanup(func() { dumpState.Store(nil) })

	path, err := writeDump(dir, time.Date(2026, 11, 30, 9, 15, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, "m9s-dump-20261130-091500.txt") {
		t.Errorf("path = %s", path)
	}
	data, _ := os.ReadFile(path)
	out := string(data)
	for _, want := range []string{"== screen ==", "focus:         mail list", "== goroutines ==", "TestWriteDump_screenAndGoroutines"} {
		if !strings.Contains(out, want) {
			t.Errorf("dump lacks %q", want)
		}
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600: stacks may name mail", info.Mode().Perm())
	}
}

// Before the UI exists a dump still has the stacks.
func TestWriteDump_beforeTheScreen(t *testing.T) {
	dumpState.Store(nil)
	path, err := writeDump(t.TempDir(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "no screen yet") || !strings.Contains(string(data), "goroutine") {
		t.Errorf("dump = %s", data)
	}
}

// m9s dump signals the m9s holding the lock, which writes the dump and
// goes on running; dump returns its path.
func TestRequestDump_runningM9sWritesIt(t *testing.T) {
	dir := t.TempDir()
	release, err := instance.Acquire(dir) // this test process is "the running m9s"
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	defer watchDumpSignal(dir)()

	path, err := requestDump(dir, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("dump %s: %v", path, err)
	}
}

// With no m9s holding the lock nothing is signalled, whatever pid the lock
// file still names.
func TestRequestDump_notRunning(t *testing.T) {
	dir := t.TempDir()
	release, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	release() // the file keeps this pid; the lock is gone
	if _, err := requestDump(dir, time.Second); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("err = %v, want not running", err)
	}
}
