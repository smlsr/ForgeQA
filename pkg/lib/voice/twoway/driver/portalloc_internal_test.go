package driver

import (
	"errors"
	"net"
	"testing"
)

func TestPortAllocator_AC3_leasesAreDistinctUntilReleased(t *testing.T) {
	a := newPortAllocator(nil)
	p1, rel1, err := a.lease("127.0.0.1", 5100, 5102)
	if err != nil {
		t.Fatal(err)
	}
	p2, rel2, err := a.lease("127.0.0.1", 5100, 5102)
	if err != nil {
		t.Fatal(err)
	}
	if p1 != 5100 || p2 != 5101 {
		t.Fatalf("leased %d and %d, want 5100 and 5101", p1, p2)
	}
	_, rel3, err := a.lease("127.0.0.1", 5100, 5102)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.lease("127.0.0.1", 5100, 5102); !errors.Is(err, ErrNoFreePort) {
		t.Errorf("fourth lease = %v, want ErrNoFreePort", err)
	}
	rel1()
	p4, _, err := a.lease("127.0.0.1", 5100, 5102)
	if err != nil || p4 != 5100 {
		t.Errorf("lease after release = %d, %v; want 5100", p4, err)
	}
	rel2()
	rel3()
}

func TestPortAllocator_AC3_skipsABusyPortAndValidatesTheRange(t *testing.T) {
	a := newPortAllocator(func(_ string, p int) bool { return p != 5100 })
	if p, _, err := a.lease("127.0.0.1", 5100, 5101); err != nil || p != 5101 {
		t.Errorf("lease = %d, %v; want 5101", p, err)
	}
	for _, r := range [][2]int{{0, 10}, {5, 3}, {1, 70000}} {
		if _, _, err := a.lease("127.0.0.1", r[0], r[1]); err == nil {
			t.Errorf("range %v accepted", r)
		}
	}
}

func TestUDPFree_AC3_seesABoundPort(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no UDP on loopback: %v", err)
	}
	defer func() { _ = pc.Close() }()
	port := pc.LocalAddr().(*net.UDPAddr).Port
	if udpFree("127.0.0.1", port) {
		t.Errorf("udpFree(%d) = true while this test holds it", port)
	}
	_ = pc.Close()
	if !udpFree("127.0.0.1", port) {
		t.Errorf("udpFree(%d) = false after it was closed", port)
	}
}
