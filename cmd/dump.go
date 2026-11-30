package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"
	"github.com/zhecho/m9s/internal/instance"
	"github.com/zhecho/m9s/internal/ui"
	"github.com/zhecho/m9s/internal/version"
)

const (
	dumpPrefix = "m9s-dump-"
	dumpWait   = 5 * time.Second // how long m9s dump waits for the file
	dumpUIWait = 2 * time.Second // how long a dump waits for the UI's state
)

var dumpCmd = &cobra.Command{
	Use:   "dump",
	Short: "Make the running m9s write a debug dump (its screen state and every goroutine's stack) without stopping it",
	Long: `dump asks the running m9s for a debug dump: what the screen holds (front page,
focus, an open prompt or dialog, account, folder, filter) and the stack of
every goroutine. m9s keeps running. The file is written to the state directory
(` + "`~/.local/state/m9s/m9s-dump-<time>.txt`" + `); dump prints its path. Use it when
m9s stops answering keys. Sending SIGUSR1 to m9s does the same.`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		path, err := requestDump(instance.StateDir(), dumpWait)
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), path)
		return nil
	},
}

func init() { rootCmd.AddCommand(dumpCmd) }

// dumpState is what the screen holds, once the UI exists; nil before.
var dumpState atomic.Pointer[func() string]

// setDumpState gives later dumps the UI's state.
func setDumpState(state func() string) { dumpState.Store(&state) }

// writeDump writes a debug dump into dir and returns its path: the version
// and pid, the UI's state, and every goroutine's stack.
func writeDump(dir string, now time.Time) (string, error) {
	path := filepath.Join(dir, dumpPrefix+now.Format("20060102-150405")+".txt")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fmt.Fprintf(f, "m9s %s, pid %d, %s\n\n== screen ==\n", version.String(), os.Getpid(), now.Format(time.RFC3339))
	if state := dumpState.Load(); state != nil {
		fmt.Fprint(f, (*state)())
	} else {
		fmt.Fprintln(f, "no screen yet (starting up)")
	}
	fmt.Fprintln(f, "\n== goroutines ==")
	if err := pprof.Lookup("goroutine").WriteTo(f, 2); err != nil { // 2: as a crash prints them
		return path, err
	}
	return path, f.Close()
}

// dumpOnSignal is what the running m9s does on SIGUSR1: write the dump and
// say where.
func dumpOnSignal(dir string) {
	path, err := writeDump(dir, time.Now())
	if err != nil {
		ui.AppLog.Warn("debug dump not written: %v", err)
		return
	}
	ui.AppLog.Info("debug dump written to %s", path)
}

// newestDump is the path of the newest dump in dir written at or after
// since, "" when there is none.
func newestDump(dir string, since time.Time) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), dumpPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && !info.ModTime().Before(since.Truncate(time.Second)) {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names) // the name holds the time
	return filepath.Join(dir, names[len(names)-1])
}
