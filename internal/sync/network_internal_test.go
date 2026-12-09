package sync

import (
	"errors"
	"fmt"
	"net"
	"syscall"
	"testing"
	"time"
)

func TestNetworkError(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"dns", fmt.Errorf("imap dial: %w", &net.DNSError{Err: "no such host", Name: "x"}), true},
		{"unreachable", fmt.Errorf("x: %w", syscall.ENETUNREACH), true},
		{"no route", fmt.Errorf("x: %w", syscall.EHOSTUNREACH), true},
		{"dial timeout", &net.OpError{Op: "dial", Err: errors.New("i/o timeout")}, true},
		{"refused", &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, false},
		{"refused text", errors.New("dial tcp 1.2.3.4:993: connection refused"), false},
		{"text only", errors.New("Get \"https://gmail.googleapis.com\": dial tcp: lookup gmail.googleapis.com: no such host"), true},
		{"read timeout", &net.OpError{Op: "read", Err: errors.New("i/o timeout")}, false},
		{"server", errors.New("500 internal error"), false},
	} {
		if got := networkError(tt.err); got != tt.want {
			t.Errorf("%s: networkError = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestSlept(t *testing.T) {
	every := 5 * time.Second
	if slept(5*time.Second, 5*time.Second, every) {
		t.Error("a normal tick is not sleep")
	}
	if slept(7*time.Second, 5*time.Second, every) {
		t.Error("a late tick is not sleep")
	}
	if !slept(time.Hour, 5*time.Second, every) {
		t.Error("an hour on the wall clock in a 5s tick is sleep")
	}
}

func TestNetwork_offlineOnlyWhenNoAddresses(t *testing.T) {
	n := NewNetwork()
	n.addrs = func() []string { return []string{"192.0.2.1"} }
	server := errors.New("500 internal error")
	if n.failed("a", server, true).offline {
		t.Error("a server error with addresses up is not offline")
	}
	n.addrs = func() []string { return nil }
	if n.failed("a", server, false).offline {
		t.Error("not offline before the account gave up")
	}
	sig := n.failed("a", server, true)
	down, back := sig.down, sig.back
	if !sig.offline {
		t.Fatal("no addresses at all: offline")
	}
	select {
	case <-down:
		t.Error("the down channel handed out after going offline must be the next one")
	default:
	}
	n.Back()
	select {
	case <-back:
	default:
		t.Error("Back must close the back channel")
	}
	if n.failed("a", server, false).offline {
		t.Error("online again after Back")
	}
}

func TestNetwork_nilIsInert(t *testing.T) {
	var n *Network
	n.setConnected("a", true)
	n.Back()
	if sig := n.failed("a", errors.New("x"), true); sig != (netSignals{}) {
		t.Error("a nil Network never says offline")
	}
}
