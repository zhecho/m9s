//go:build !unix

package cmd

import (
	"errors"
	"time"
)

// watchDumpSignal does nothing off Unix: there is no SIGUSR1.
func watchDumpSignal(string) (stop func()) { return func() {} }

// requestDump is not available off Unix.
func requestDump(string, time.Duration) (string, error) {
	return "", errors.New("m9s dump works on macOS and Linux only")
}
