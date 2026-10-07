package driver

import (
	"errors"
	"net"
	"strconv"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestPortPool_AC6_concurrentAcquiresNeverShareAPort(t *testing.T) {
	p := NewPortPool()
	p.probe = func(string, int) bool { return true }
	var mu sync.Mutex
	seen := map[int]bool{}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			port, _, err := p.Acquire("127.0.0.1", [2]int{5100, 5199})
			if err != nil {
				t.Errorf("Acquire: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if seen[port] {
				t.Errorf("port %d handed out twice", port)
			}
			seen[port] = true
		}()
	}
	wg.Wait()
}

func TestPortPool_AC6_releaseFreesThePortAfterTheRangeWraps(t *testing.T) {
	p := NewPortPool()
	p.probe = func(string, int) bool { return true }
	a, releaseA, err := p.Acquire("127.0.0.1", [2]int{5100, 5101})
	must(t, err)
	b, _, err := p.Acquire("127.0.0.1", [2]int{5100, 5101})
	must(t, err)
	if a == b {
		t.Fatalf("both got %d", a)
	}
	if _, _, err := p.Acquire("127.0.0.1", [2]int{5100, 5101}); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("exhausted range: err = %v, want ErrConflict", err)
	}
	releaseA()
	c, _, err := p.Acquire("127.0.0.1", [2]int{5100, 5101})
	must(t, err)
	if c != a {
		t.Errorf("after release got %d, want %d", c, a)
	}
}

func TestPortPool_AC6_aPortAnotherProcessHoldsIsSkipped(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	must(t, err)
	defer func() { _ = pc.Close() }()
	_, busyStr, _ := net.SplitHostPort(pc.LocalAddr().String())
	busy, _ := strconv.Atoi(busyStr)

	p := NewPortPool()
	if _, _, err := p.Acquire("127.0.0.1", [2]int{busy, busy}); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("busy port: err = %v, want ErrConflict", err)
	}
	if bindable("127.0.0.1", busy) {
		t.Errorf("bindable reports the held port %d as free", busy)
	}
}

func TestPortPool_AC6_aFreePortIsBindable(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	_, portStr, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.Atoi(portStr)
	must(t, l.Close())
	got, release, err := NewPortPool().Acquire("127.0.0.1", [2]int{port, port})
	if err != nil {
		t.Skipf("port %d was taken in between: %v", port, err)
	}
	defer release()
	if got != port {
		t.Errorf("got %d, want %d", got, port)
	}
}

func TestPortPool_AC6_invalidRangesAreRejected(t *testing.T) {
	for _, r := range [][2]int{{0, 10}, {5200, 5100}, {5100, 70000}} {
		if _, _, err := NewPortPool().Acquire("127.0.0.1", r); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("range %v: err = %v, want ErrInvalid", r, err)
		}
	}
}
