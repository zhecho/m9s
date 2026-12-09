package sync_test

import (
	"context"
	"net"
	"testing"
	"time"

	msync "github.com/zhecho/m9s/internal/sync"
)

var errNoHost = &net.DNSError{Err: "no such host", Name: "imap.example.com", IsNotFound: true}

func (m *mockClient) setConnectErr(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connectErr = err
}

// startShared starts an engine named name on n, with mc as both connections.
func startShared(t *testing.T, name string, n *msync.Network, mc *mockClient,
	backoff func(int) time.Duration) (*msync.Engine, chan msync.Event) {
	t.Helper()
	events := make(chan msync.Event, 256)
	eng := msync.NewEngineWithClients(newTestAccount(name), events, mc, mc)
	eng.SetBackoff(backoff)
	eng.SetNetwork(n)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	eng.Start(ctx)
	return eng, events
}

// failUntil reads failures until one matches done, and returns it.
func failUntil(t *testing.T, events <-chan msync.Event, done func(msync.AccountStatus) bool) msync.AccountStatus {
	t.Helper()
	for {
		if st := nextStatus(t, events, msync.StateFailed); done(st) {
			return st
		}
	}
}

func TestEngine_stopsAfterMaxAttempts(t *testing.T) {
	mc := newMock(inboxOnly())
	mc.connectErr = errRefused
	eng, events := startEngine(t, mc, mc)

	for i := 1; i < msync.MaxAttempts; i++ {
		if st := nextStatus(t, events, msync.StateFailed); st.GaveUp || st.RetryIn == 0 {
			t.Fatalf("attempt %d: GaveUp = %v RetryIn = %v, want a retry", st.Attempt, st.GaveUp, st.RetryIn)
		}
	}
	st := nextStatus(t, events, msync.StateFailed)
	if st.Attempt != msync.MaxAttempts || !st.GaveUp || st.Offline || st.RetryIn != 0 {
		t.Fatalf("last failure = %+v, want attempt %d, GaveUp, not Offline, RetryIn 0", st, msync.MaxAttempts)
	}
	expectNoStatus(t, events, msync.StateConnecting, 50*time.Millisecond)

	// S tries again, counting from 1.
	eng.Retry()
	nextStatus(t, events, msync.StateConnecting)
	if st := nextStatus(t, events, msync.StateFailed); st.Attempt != 1 || st.GaveUp {
		t.Errorf("after Retry: Attempt = %d GaveUp = %v, want 1 and false", st.Attempt, st.GaveUp)
	}
}

func TestEngine_noNetworkStopsEveryAccountAndBackRestartsThem(t *testing.T) {
	n := msync.NewNetwork()
	a, b := newMock(inboxOnly()), newMock(inboxOnly())
	a.connectErr, b.connectErr = errNoHost, errNoHost
	_, evA := startShared(t, "a", n, a, func(int) time.Duration { return time.Millisecond })
	_, evB := startShared(t, "b", n, b, func(int) time.Duration { return time.Hour })

	nextStatus(t, evB, msync.StateFailed) // b waits an hour for its second try
	st := failUntil(t, evA, func(st msync.AccountStatus) bool { return st.Attempt == msync.MaxAttempts })
	if !st.Offline || st.GaveUp || st.RetryIn != 0 {
		t.Fatalf("a after %d tries = %+v, want Offline, RetryIn 0", msync.MaxAttempts, st)
	}
	if st := nextStatus(t, evB, msync.StateFailed); !st.Offline || st.RetryIn != 0 {
		t.Fatalf("b = %+v, want Offline too", st)
	}
	expectNoStatus(t, evA, msync.StateConnecting, 50*time.Millisecond)

	a.setConnectErr(nil)
	b.setConnectErr(nil)
	n.Back()
	if st := nextStatus(t, evA, msync.StateConnected); !st.Recovered {
		t.Error("a: Connected after the network came back must be Recovered")
	}
	nextStatus(t, evB, msync.StateConnected)
}

func TestEngine_anyConnectRestartsOfflineAccounts(t *testing.T) {
	n := msync.NewNetwork()
	a, b := newMock(inboxOnly()), newMock(inboxOnly())
	a.connectErr, b.connectErr = errNoHost, errNoHost
	_, evA := startShared(t, "a", n, a, func(int) time.Duration { return time.Millisecond })
	engB, evB := startShared(t, "b", n, b, func(int) time.Duration { return time.Hour })

	failUntil(t, evA, func(st msync.AccountStatus) bool { return st.Offline })
	failUntil(t, evB, func(st msync.AccountStatus) bool { return st.Offline })

	a.setConnectErr(nil)
	b.setConnectErr(nil)
	engB.Retry() // b connects: the network is there, a tries again
	nextStatus(t, evB, msync.StateConnected)
	nextStatus(t, evA, msync.StateConnected)
}

func TestEngine_connectedAccountMeansNotOffline(t *testing.T) {
	n := msync.NewNetwork()
	ok, bad := newMock(inboxOnly()), newMock(inboxOnly())
	bad.connectErr = errNoHost
	_, evOK := startShared(t, "ok", n, ok, func(int) time.Duration { return time.Millisecond })
	nextStatus(t, evOK, msync.StateConnected)
	_, evBad := startShared(t, "bad", n, bad, func(int) time.Duration { return time.Millisecond })

	st := failUntil(t, evBad, func(st msync.AccountStatus) bool { return st.Attempt == msync.MaxAttempts })
	if !st.GaveUp || st.Offline {
		t.Fatalf("bad = %+v, want GaveUp, not Offline, while another account is connected", st)
	}
	expectNoStatus(t, evOK, msync.StateFailed, 50*time.Millisecond)
}

func TestEngine_wakeRetriesAtOnceWithFreshCount(t *testing.T) {
	n := msync.NewNetwork()
	mc := newMock(inboxOnly())
	mc.connectErrs = []error{errNoHost, errNoHost, errNoHost}
	_, events := startShared(t, "a", n, mc, func(attempt int) time.Duration {
		if attempt < 2 {
			return time.Millisecond
		}
		return time.Hour
	})
	if st := failUntil(t, events, func(st msync.AccountStatus) bool { return st.Attempt == 2 }); st.RetryIn != time.Hour {
		t.Fatalf("attempt 2 RetryIn = %v, want 1h", st.RetryIn)
	}
	n.Back() // the computer woke
	if st := nextStatus(t, events, msync.StateFailed); st.Attempt != 1 {
		t.Errorf("after wake: Attempt = %d, want 1 (fresh tries)", st.Attempt)
	}
}

func TestEngine_anotherConnectRetriesAtOnceKeepingCount(t *testing.T) {
	n := msync.NewNetwork()
	a, b := newMock(inboxOnly()), newMock(inboxOnly())
	a.connectErrs = []error{errNoHost, errNoHost}
	b.connectErr = errNoHost
	_, evA := startShared(t, "a", n, a, func(int) time.Duration { return time.Hour })
	engB, evB := startShared(t, "b", n, b, func(int) time.Duration { return time.Hour })

	nextStatus(t, evA, msync.StateFailed) // a waits an hour
	nextStatus(t, evB, msync.StateFailed)
	b.setConnectErr(nil)
	engB.Retry() // b connects: a tries at once
	nextStatus(t, evB, msync.StateConnected)
	if st := nextStatus(t, evA, msync.StateFailed); st.Attempt != 2 {
		t.Errorf("a after b connected: Attempt = %d, want 2 (count kept)", st.Attempt)
	}
}

func TestEngine_gaveUpIgnoresWake(t *testing.T) {
	n := msync.NewNetwork()
	mc := newMock(inboxOnly())
	mc.connectErr = errRefused
	_, events := startShared(t, "a", n, mc, func(int) time.Duration { return time.Millisecond })
	if st := failUntil(t, events, func(st msync.AccountStatus) bool { return st.Attempt == msync.MaxAttempts }); !st.GaveUp {
		t.Fatalf("last failure = %+v, want GaveUp", st)
	}
	n.Back()
	expectNoStatus(t, events, msync.StateConnecting, 50*time.Millisecond)
}
