package ids

import (
	"errors"
	"io"
	mrand "math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIds_New_IsValidAndSortable(t *testing.T) {
	const n = 20000
	seen := make([]string, n)
	for i := range seen {
		seen[i] = New()
		if err := Validate(seen[i]); err != nil {
			t.Fatal(err)
		}
	}
	if !sort.StringsAreSorted(seen) {
		t.Fatal("ids are not monotonic")
	}
	for i := 1; i < n; i++ {
		if seen[i] == seen[i-1] {
			t.Fatalf("duplicate id %s", seen[i])
		}
	}
}

func TestIds_New_UniqueAcrossGoroutines(t *testing.T) {
	var (
		mu  sync.Mutex
		all = map[string]bool{}
		wg  sync.WaitGroup
	)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]string, 2000)
			for i := range local {
				local[i] = New()
			}
			mu.Lock()
			defer mu.Unlock()
			for _, id := range local {
				if all[id] {
					t.Errorf("duplicate %s", id)
				}
				all[id] = true
			}
		}()
	}
	wg.Wait()
	if len(all) != 16000 {
		t.Fatalf("got %d ids", len(all))
	}
}

func TestIds_NewPrefixed(t *testing.T) {
	id := NewPrefixed("run")
	if !strings.HasPrefix(id, "run_") || len(id) != len("run_")+26 {
		t.Fatalf("unexpected id %q", id)
	}
	if err := ValidatePrefixed("run", id); err != nil {
		t.Fatal(err)
	}
}

func TestIds_Validate(t *testing.T) {
	good := New()
	for name, id := range map[string]string{
		"empty":     "",
		"short":     good[:25],
		"long":      good + "0",
		"lowercase": strings.ToLower(good),
		"bad chars": "UUUUUUUUUUUUUUUUUUUUUUUUUU",
		"overflow":  "ZZZZZZZZZZZZZZZZZZZZZZZZZZ",
	} {
		if err := Validate(id); err == nil {
			t.Errorf("%s: %q should be invalid", name, id)
		}
	}
}

func TestIds_ValidatePrefixed(t *testing.T) {
	good := New()
	if err := ValidatePrefixed("run", "step_"+good); !errors.Is(err, ErrPrefix) {
		t.Fatalf("wrong prefix: %v", err)
	}
	if err := ValidatePrefixed("", "_"+good); !errors.Is(err, ErrPrefix) {
		t.Fatalf("empty prefix: %v", err)
	}
	if err := ValidatePrefixed("run", "run_nope"); err == nil || errors.Is(err, ErrPrefix) {
		t.Fatalf("bad ulid: %v", err)
	}
}

// maxFirstReader yields an all-ones entropy block first so the next id in the
// same millisecond overflows the monotonic counter, then pseudo-random bytes.
type maxFirstReader struct {
	rng  *mrand.Rand
	sent int
}

func (m *maxFirstReader) Read(p []byte) (int, error) {
	for i := range p {
		if m.sent < 10 {
			p[i] = 0xFF
			m.sent++
			continue
		}
		p[i] = byte(m.rng.Intn(256))
	}
	return len(p), nil
}

func TestIds_MonotonicOverflowReseeds(t *testing.T) {
	fixed := time.UnixMilli(1_700_000_000_000)
	g := newGenerator(func() time.Time { return fixed }, &maxFirstReader{rng: mrand.New(mrand.NewSource(1))})
	prev, err := g.next()
	if err != nil {
		t.Fatal(err)
	}
	// All-ones entropy overflows the counter on the second call in one millisecond.
	next, err := g.next()
	if err != nil {
		t.Fatalf("overflow must reseed, got %v", err)
	}
	if err := Validate(next); err != nil || next == prev {
		t.Fatalf("bad id after reseed: %q (%v)", next, err)
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestIds_EntropyFailure(t *testing.T) {
	g := newGenerator(time.Now, failReader{})
	if _, err := g.next(); err == nil {
		t.Fatal("expected error")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("mustNext must panic when entropy fails")
		}
	}()
	g.mustNext()
}
