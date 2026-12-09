package sync

import (
	"context"
	"errors"
	"net"
	"sort"
	"strings"
	gosync "sync"
	"syscall"
	"time"
)

// MaxAttempts is how many times in a row an account tries to connect by
// itself. After that it stops and waits: for S, or, when the computer is
// offline, for the network to come back.
const MaxAttempts = 10

// networkWatchEvery is how often Network.Watch looks at the computer's own
// network addresses and clock. Nothing is sent over the network.
const networkWatchEvery = 5 * time.Second

// Network is shared by every account. When an account stops after
// MaxAttempts failures and the computer looks offline (the lid was closed,
// no Wi-Fi, no route), every account stops trying. They all try again when
// the network comes back: the computer wakes from sleep, its addresses
// change, or any account connects. Accounts still counting their tries try
// at once then too, without waiting out their delay. A nil *Network shares
// nothing: each account only stops after its own MaxAttempts failures.
type Network struct {
	mu        gosync.Mutex
	offline   bool
	connected map[string]bool
	// Each is closed when it happens, then replaced.
	down   chan struct{} // the network is found gone
	back   chan struct{} // it came back
	woke   chan struct{} // the computer woke or its addresses changed
	joined chan struct{} // an account connected
	addrs  func() []string
}

// netSignals is what a failed account waits on, all read at one moment.
type netSignals struct {
	offline                  bool
	down, back, woke, joined <-chan struct{}
}

// NewNetwork makes the gate the accounts share.
func NewNetwork() *Network {
	return &Network{
		connected: map[string]bool{},
		down:      make(chan struct{}),
		back:      make(chan struct{}),
		woke:      make(chan struct{}),
		joined:    make(chan struct{}),
		addrs:     localAddrs,
	}
}

// setConnected records whether account name is connected. A connection
// proves the network is there: offline accounts try again, and those
// counting their tries try at once.
func (n *Network) setConnected(name string, ok bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if !ok {
		delete(n.connected, name)
		return
	}
	n.connected[name] = true
	n.markBackLocked()
	close(n.joined)
	n.joined = make(chan struct{})
}

// failed records a failed attempt of account name. gaveUp is set when the
// account used up its MaxAttempts. It reports whether the computer counts
// as offline now, with the channels to wait on, read at the same moment.
func (n *Network) failed(name string, err error, gaveUp bool) netSignals {
	if n == nil {
		return netSignals{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.connected, name)
	if !n.offline && gaveUp && len(n.connected) == 0 && (networkError(err) || len(n.addrs()) == 0) {
		n.offline = true
		close(n.down)
		n.down = make(chan struct{})
	}
	return netSignals{offline: n.offline, down: n.down, back: n.back, woke: n.woke, joined: n.joined}
}

// Back says the network may be there again (the computer woke, its
// addresses changed): every account stopped because the computer was
// offline, or still counting its tries, tries at once with MaxAttempts
// fresh tries.
func (n *Network) Back() {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.markBackLocked()
	close(n.woke)
	n.woke = make(chan struct{})
}

func (n *Network) markBackLocked() {
	if !n.offline {
		return
	}
	n.offline = false
	close(n.back)
	n.back = make(chan struct{})
}

// Watch calls Back when the computer wakes from sleep or its network
// addresses change, until ctx ends. Non-blocking.
func (n *Network) Watch(ctx context.Context) {
	if n == nil {
		return
	}
	go n.watch(ctx, networkWatchEvery)
}

func (n *Network) watch(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	prev := time.Now()
	last := strings.Join(n.addrs(), " ")
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		now := time.Now()
		cur := strings.Join(n.addrs(), " ")
		changed := cur != last && cur != ""
		if slept(now.Round(0).Sub(prev.Round(0)), now.Sub(prev), every) || changed {
			n.Back()
		}
		prev, last = now, cur
	}
}

// slept tells from the time that passed on the wall clock and on the
// monotonic clock, which stands still while the computer sleeps, that the
// computer slept: the wall clock moved on by more than every beyond it.
func slept(wall, mono, every time.Duration) bool {
	return wall-mono > every
}

// networkError tells an error meaning the server could not be reached at
// all: no name lookup, no route, a dial that timed out. A server that
// refuses the connection is reachable, so that is not one.
func networkError(err error) bool {
	if err == nil || errors.Is(err, syscall.ECONNREFUSED) {
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return true
	}
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETDOWN) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	// Some errors only keep the text of what went wrong.
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "connection refused") {
		return false
	}
	for _, s := range []string{"no such host", "network is unreachable", "no route to host", "network is down", "dial tcp"} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

// localAddrs lists the computer's usable addresses: those of interfaces
// that are up, not loopback and not link-local, sorted.
func localAddrs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.IsGlobalUnicast() {
				out = append(out, ipn.IP.String())
			}
		}
	}
	sort.Strings(out)
	return out
}

// failure is one failed connection attempt of an account.
type failure struct {
	err       error
	attempt   int           // 1 for the first failure of a streak
	retryIn   time.Duration // the backoff's delay for this attempt
	ownerOnly bool          // only the owner can fix it: never retried by itself
}

// waitAfterFailure reports f with emit and blocks until the account should
// connect again: its delay elapsed, retry fired, the network came back, or
// — while it counts its tries — the computer woke or another account
// connected. fresh tells the caller to count attempts from 0 again (the
// account had stopped, or the computer woke); ok is false when ctx ended or
// emit failed.
func waitAfterFailure(ctx context.Context, n *Network, name string, f failure,
	retry <-chan struct{}, emit func(AccountStatus) bool) (fresh, ok bool) {
	gaveUp := !f.ownerOnly && f.attempt >= MaxAttempts
	sig := n.failed(name, f.err, gaveUp)
	offline := sig.offline && !f.ownerOnly
	retryIn := f.retryIn
	if f.ownerOnly || gaveUp || offline {
		retryIn = 0
	}
	st := AccountStatus{State: StateFailed, Err: f.err, Attempt: f.attempt, RetryIn: retryIn,
		GaveUp: gaveUp && !offline, Offline: offline}
	if !emit(st) {
		return false, false
	}
	var elapsed <-chan time.Time
	if retryIn > 0 {
		timer := time.NewTimer(retryIn)
		defer timer.Stop()
		elapsed = timer.C
	}
	for {
		var wentDown, cameBack, woke, joined <-chan struct{}
		switch {
		case f.ownerOnly:
		case offline:
			cameBack = sig.back
		case gaveUp: // stopped for its own reason: S, or the network going
			wentDown = sig.down
		default: // counting its tries
			wentDown, woke, joined = sig.down, sig.woke, sig.joined
		}
		select {
		case <-ctx.Done():
			return false, false
		case <-retry:
			return gaveUp || offline, true
		case <-elapsed:
			return false, true
		case <-cameBack:
			return true, true
		case <-woke:
			return true, true
		case <-joined:
			return false, true
		case <-wentDown:
			// Another account found the computer offline: stop too.
			offline, elapsed = true, nil
			st.Offline, st.GaveUp, st.RetryIn = true, false, 0
			if !emit(st) {
				return false, false
			}
		}
	}
}
