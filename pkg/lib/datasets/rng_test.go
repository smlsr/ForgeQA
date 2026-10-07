package datasets

import "testing"

func TestRNG_matchesThePCGReferenceVectors(t *testing.T) {
	// pcg32-demo: pcg32_srandom_r(&rng, 42u, 54u), first six outputs.
	want := []uint32{0xa15c02b7, 0x7b47f409, 0xba1d3330, 0x83d2f293, 0xbfa4784b, 0xcbed606e}
	r := newRNG(42, 54)
	for i, w := range want {
		if got := r.next(); got != w {
			t.Fatalf("output %d = %#x, want %#x", i, got, w)
		}
	}
}

func TestRNG_boundedDrawsStayInRangeAndCoverIt(t *testing.T) {
	r := newRNG(1, 2)
	seen := map[int]bool{}
	for i := 0; i < 5000; i++ {
		n := r.intn(7)
		if n < 0 || n > 6 {
			t.Fatalf("intn(7) = %d", n)
		}
		seen[n] = true
		if v := r.between(-3, 3); v < -3 || v > 3 {
			t.Fatalf("between(-3,3) = %d", v)
		}
		if f := r.float(); f < 0 || f >= 1 {
			t.Fatalf("float() = %v", f)
		}
	}
	if len(seen) != 7 {
		t.Errorf("intn(7) produced %d distinct values, want 7", len(seen))
	}
}

func TestRNG_tablesHaveIndependentStreams(t *testing.T) {
	a, b := tableRNG(42, "customers"), tableRNG(42, "orders")
	a1, a2, b1, b2 := a.next(), a.next(), b.next(), b.next()
	if a1 == b1 && a2 == b2 {
		t.Errorf("two tables share a stream")
	}
	x, y := tableRNG(42, "customers"), tableRNG(42, "customers")
	for i := 0; i < 10; i++ {
		if x.next() != y.next() {
			t.Fatalf("the same table and seed diverged at draw %d", i)
		}
	}
	if tableRNG(42, "customers").next() == tableRNG(43, "customers").next() &&
		tableRNG(42, "customers").uint64() == tableRNG(43, "customers").uint64() {
		t.Errorf("seeds 42 and 43 share a stream")
	}
}
