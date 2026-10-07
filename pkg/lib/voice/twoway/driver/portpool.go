package driver

import (
	"fmt"
	"net"
	"strconv"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// PortPool hands out -listen ports. A port is reserved until released, so
// concurrent calls of one process never share one, and each candidate is
// probed so a port another process holds is skipped.
type PortPool struct {
	mu    sync.Mutex
	taken map[int]bool
	next  int
	probe func(bind string, port int) bool
}

// NewPortPool returns a pool that probes ports by binding them.
func NewPortPool() *PortPool {
	return &PortPool{taken: map[int]bool{}, probe: bindable}
}

// Acquire reserves a free port of the inclusive range on bind and returns it
// with the function that releases it. The search starts after the port handed
// out last, so a port freed by a finished call is not the next one reused.
func (p *PortPool) Acquire(bind string, rng [2]int) (int, func(), error) {
	lo, hi := rng[0], rng[1]
	if lo <= 0 || hi < lo || hi > 65535 {
		return 0, nil, fmt.Errorf("%w: port range %d-%d", ports.ErrInvalid, lo, hi)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	size := hi - lo + 1
	start := 0
	if p.next >= lo && p.next <= hi {
		start = p.next - lo
	}
	for i := 0; i < size; i++ {
		port := lo + (start+i)%size
		if p.taken[port] || !p.probe(bind, port) {
			continue
		}
		p.taken[port] = true
		p.next = port + 1
		return port, func() { p.release(port) }, nil
	}
	return 0, nil, fmt.Errorf("%w: no free listen port in %d-%d on %s", ports.ErrConflict, lo, hi, bind)
}

func (p *PortPool) release(port int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.taken, port)
}

// bindable reports whether UDP and TCP port are both free on bind. twoway
// listens for SIP on whichever transport the route uses.
func bindable(bind string, port int) bool {
	addr := net.JoinHostPort(bind, strconv.Itoa(port))
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return false
	}
	_ = pc.Close()
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}
