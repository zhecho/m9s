//go:build unix

package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zhecho/m9s/internal/instance"
)

// watchDumpSignal makes m9s write a debug dump into dir on every SIGUSR1,
// and keep running. stop ends the watch.
func watchDumpSignal(dir string) (stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGUSR1)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-ch:
				dumpOnSignal(dir)
			case <-done:
				return
			}
		}
	}()
	return func() {
		signal.Stop(ch)
		close(done)
	}
}

// requestDump asks the m9s holding the lock in dir for a dump and waits up
// to wait for the file. Only a pid that holds the lock is signalled: the
// default for SIGUSR1 is to end a process.
func requestDump(dir string, wait time.Duration) (string, error) {
	pid := instance.Running(dir)
	if pid == 0 {
		return "", errors.New("m9s is not running")
	}
	asked := time.Now()
	if err := syscall.Kill(pid, syscall.SIGUSR1); err != nil {
		return "", fmt.Errorf("signal m9s (pid %d): %w", pid, err)
	}
	for deadline := asked.Add(wait); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if path := newestDump(dir, asked); path != "" {
			return path, nil
		}
	}
	return "", fmt.Errorf("m9s (pid %d) wrote no dump within %s: it may be older than v1.8.1, or blocked before it could write", pid, wait)
}
