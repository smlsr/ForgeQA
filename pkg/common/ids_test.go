package common

import (
	"sort"
	"testing"
	"time"
)

func TestIDs_newIDIsAValidULID(t *testing.T) {
	id := NewID()
	if len(id) != 26 || !ValidID(id) {
		t.Fatalf("NewID() = %q is not a ULID", id)
	}
	if _, err := ParseID(id); err != nil {
		t.Fatal(err)
	}
}

func TestIDs_uniqueAndSortableWithinAMillisecond(t *testing.T) {
	const n = 5000
	seen := make(map[string]bool, n)
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := NewID()
		if seen[id] {
			t.Fatalf("duplicate id %s", id)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if !sort.StringsAreSorted(ids) {
		t.Fatal("ids created in sequence do not sort in creation order")
	}
}

func TestIDs_embeddedTimeRoundTrips(t *testing.T) {
	at := time.Date(2026, 10, 6, 18, 0, 0, 123_000_000, time.UTC)
	var r [10]byte
	id := encodeID(uint64(at.UnixMilli()), r)
	got, err := IDTime(id)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(at) {
		t.Fatalf("IDTime(%s) = %s, want %s", id, got, at)
	}
}

// Expected strings were computed independently with a Python Crockford base32 encoder.
func TestIDs_knownEncoding(t *testing.T) {
	var zero [10]byte
	if got := encodeID(1577836800000, zero); got != "01DXF6DT000000000000000000" {
		t.Fatalf("zero random part: got %s", got)
	}
	seq := [10]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if got := encodeID(1577836800000, seq); got != "01DXF6DT00041061050R3GG28A" {
		t.Fatalf("sequential random part: got %s", got)
	}
}

func TestIDs_clockGoingBackwardsKeepsOrder(t *testing.T) {
	first := newIDAt(time.Now())
	second := newIDAt(time.Now().Add(-time.Hour))
	if second <= first {
		t.Fatalf("%s should sort after %s", second, first)
	}
}

func TestIDs_validID(t *testing.T) {
	cases := map[string]bool{
		"01ARZ3NDEKTSV4RRFFQ69G5FAV":  true,
		"":                            false,
		"01ARZ3NDEKTSV4RRFFQ69G5FA":   false,
		"01ARZ3NDEKTSV4RRFFQ69G5FAVX": false,
		"81ARZ3NDEKTSV4RRFFQ69G5FAV":  false,
		"01ARZ3NDEKTSV4RRFFQ69G5FAI":  false,
		"01arz3ndektsv4rrffq69g5fav":  false,
	}
	for in, want := range cases {
		if got := ValidID(in); got != want {
			t.Errorf("ValidID(%q) = %v, want %v", in, got, want)
		}
	}
	if _, err := ParseID("nope"); err != ErrInvalidID {
		t.Fatalf("ParseID error = %v", err)
	}
	if _, err := IDTime("nope"); err != ErrInvalidID {
		t.Fatalf("IDTime error = %v", err)
	}
}
