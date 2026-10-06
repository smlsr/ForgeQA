package clock

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClock_FakeAdvanceAndSet(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	f := NewFake(start)
	if !f.Now().Equal(start) {
		t.Fatalf("Now = %v", f.Now())
	}
	f.Advance(time.Minute)
	if got := f.Now(); !got.Equal(start.Add(time.Minute)) {
		t.Fatalf("after Advance: %v", got)
	}
	other := start.Add(24 * time.Hour)
	f.Set(other)
	if !f.Now().Equal(other) {
		t.Fatalf("after Set: %v", f.Now())
	}
}

func TestClock_FakeSleepRecordsAndAdvances(t *testing.T) {
	start := time.Unix(1000, 0)
	f := NewFake(start)
	for _, d := range []time.Duration{time.Second, 0, 3 * time.Second} {
		if err := f.Sleep(context.Background(), d); err != nil {
			t.Fatal(err)
		}
	}
	got := f.Sleeps()
	if len(got) != 3 || got[0] != time.Second || got[1] != 0 || got[2] != 3*time.Second {
		t.Fatalf("sleeps = %v", got)
	}
	if !f.Now().Equal(start.Add(4 * time.Second)) {
		t.Fatalf("now = %v", f.Now())
	}
	got[0] = time.Hour
	if f.Sleeps()[0] != time.Second {
		t.Fatal("Sleeps must return a copy")
	}
}

func TestClock_FakeSleepHonoursCancelledContext(t *testing.T) {
	f := NewFake(time.Unix(0, 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.Sleep(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if len(f.Sleeps()) != 0 {
		t.Fatal("cancelled sleep must not be recorded")
	}
}

func TestClock_RealNowIsCurrent(t *testing.T) {
	if d := time.Since(Real{}.Now()); d < 0 || d > time.Second {
		t.Fatalf("Real.Now off by %v", d)
	}
}

func TestClock_RealSleep(t *testing.T) {
	var c Clock = Real{}
	if err := c.Sleep(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := c.Sleep(context.Background(), 20*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 20*time.Millisecond {
		t.Fatal("slept too little")
	}
}

func TestClock_RealSleepCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (Real{}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-cancelled: %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel2()
	if err := (Real{}).Sleep(ctx2, time.Hour); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
}
