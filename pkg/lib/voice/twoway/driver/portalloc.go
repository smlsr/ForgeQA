package driver

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
)

// ErrNoFreePort means every port of the range is leased by another call or busy.
var ErrNoFreePort = errors.New("driver: no free -listen port in the range")

// portAllocator leases -listen ports. A lease lasts until release, so two calls
// that overlap never share a port. probe, when set, also skips a port some
// other process holds.
type portAllocator struct {
	mu     sync.Mutex
	leased map[int]bool
	probe  func(bind string, port int) bool
}

func newPortAllocator(probe func(bind string, port int) bool) *portAllocator {
	return &portAllocator{leased: map[int]bool{}, probe: probe}
}

// lease returns the lowest free port in [min, max] and the function that gives it back.
func (a *portAllocator) lease(bind string, lo, hi int) (int, func(), error) {
	if lo <= 0 || hi < lo || hi > 65535 {
		return 0, nil, fmt.Errorf("driver: port range %d-%d is invalid", lo, hi)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for p := lo; p <= hi; p++ {
		if a.leased[p] || (a.probe != nil && !a.probe(bind, p)) {
			continue
		}
		a.leased[p] = true
		return p, func() {
			a.mu.Lock()
			delete(a.leased, p)
			a.mu.Unlock()
		}, nil
	}
	return 0, nil, fmt.Errorf("%w: %d-%d", ErrNoFreePort, lo, hi)
}

// udpFree reports whether a UDP socket can be bound on bind:port here. twoway
// listens for SIP on UDP.
func udpFree(bind string, port int) bool {
	pc, err := net.ListenPacket("udp", net.JoinHostPort(bind, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = pc.Close()
	return true
}
