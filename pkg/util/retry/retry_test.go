package retry

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var errTransient = errors.New("transient")

func failTimes(n int) (func(context.Context) error, *int) {
	calls := 0
	return func(context.Context) error {
		calls++
		if calls <= n {
			return errTransient
		}
		return nil
	}, &calls
}

func TestRetry_AC4_ExponentialBackoffWithFakeClock(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	cfg := Config{
		MaxAttempts: 5,
		BaseDelay:   100 * time.Millisecond,
		MaxDelay:    time.Second,
		Multiplier:  2,
		Jitter:      0.5,
		RetryIf:     func(err error) bool { return errors.Is(err, errTransient) },
		Clock:       fake,
	}
	fn, calls := failTimes(2)
	if err := Do(context.Background(), cfg, fn); err != nil {
		t.Fatalf("Do: %v", err)
	}
	if *calls != 3 {
		t.Fatalf("succeeded on attempt %d, want 3", *calls)
	}
	sleeps := fake.Sleeps()
	if len(sleeps) != 2 {
		t.Fatalf("sleeps = %v", sleeps)
	}
	for i, d := range sleeps {
		ceiling := time.Duration(float64(cfg.BaseDelay) * float64(int(1)<<i))
		if d < ceiling/2 || d > ceiling {
			t.Errorf("sleep[%d] = %v, want within [%v, %v]", i, d, ceiling/2, ceiling)
		}
		if d > cfg.MaxDelay {
			t.Errorf("sleep[%d] = %v exceeds MaxDelay", i, d)
		}
	}
	if sleeps[1] < sleeps[0] {
		t.Errorf("backoff must grow: %v", sleeps)
	}
}

func TestRetry_AC4_GrowthIsExactlyExponentialWithoutJitter(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	cfg := Config{MaxAttempts: 6, BaseDelay: 10 * time.Millisecond, MaxDelay: 70 * time.Millisecond, Clock: fake, Rand: func() float64 { return 0.999999999999 }}
	fn, _ := failTimes(5)
	if err := Do(context.Background(), cfg, fn); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{10, 20, 40, 70, 70}
	for i, w := range want {
		got := fake.Sleeps()[i]
		if diff := got - w*time.Millisecond; diff < -time.Microsecond || diff > time.Microsecond {
			t.Errorf("sleep[%d] = %v, want %v", i, got, w*time.Millisecond)
		}
	}
}

func TestRetry_JitterBoundsFollowRand(t *testing.T) {
	cfg := Config{BaseDelay: time.Second, Jitter: 0.5, Rand: func() float64 { return 0 }}.withDefaults()
	if got := cfg.backoff(1); got != 500*time.Millisecond {
		t.Fatalf("rand=0: %v", got)
	}
}

func TestRetry_GivesUpAfterMaxAttempts(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	fn, calls := failTimes(100)
	err := Do(context.Background(), Config{MaxAttempts: 3, Clock: fake}, fn)
	if !errors.Is(err, errTransient) {
		t.Fatalf("err = %v", err)
	}
	if *calls != 3 || len(fake.Sleeps()) != 2 {
		t.Fatalf("calls=%d sleeps=%v", *calls, fake.Sleeps())
	}
}

func TestRetry_RetryIfFalseStopsAtOnce(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	fn, calls := failTimes(100)
	err := Do(context.Background(), Config{RetryIf: func(error) bool { return false }, Clock: fake}, fn)
	if err != errTransient || *calls != 1 || len(fake.Sleeps()) != 0 {
		t.Fatalf("err=%v calls=%d sleeps=%v", err, *calls, fake.Sleeps())
	}
}

func TestRetry_HonoursRetryAfter(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	calls := 0
	fn := func(context.Context) error {
		calls++
		switch calls {
		case 1:
			return AfterError(errTransient, 7*time.Second)
		case 2:
			return AfterError(errTransient, time.Hour)
		}
		return nil
	}
	cfg := Config{MaxAttempts: 4, BaseDelay: time.Millisecond, MaxRetryAfter: time.Minute, Clock: fake}
	if err := Do(context.Background(), cfg, fn); err != nil {
		t.Fatal(err)
	}
	got := fake.Sleeps()
	if len(got) != 2 || got[0] != 7*time.Second || got[1] != time.Minute {
		t.Fatalf("sleeps = %v", got)
	}
}

func TestRetry_AfterErrorNilAndUnwrap(t *testing.T) {
	if AfterError(nil, time.Second) != nil {
		t.Fatal("nil must stay nil")
	}
	e := AfterError(errTransient, time.Second)
	if !errors.Is(e, errTransient) || e.Error() != "transient" {
		t.Fatalf("unwrap/message broken: %v", e)
	}
	if d, ok := retryAfter(e); !ok || d != time.Second {
		t.Fatalf("retryAfter = %v %v", d, ok)
	}
	if _, ok := retryAfter(errTransient); ok {
		t.Fatal("plain error has no Retry-After")
	}
}

func TestRetry_ContextEndsDoNotRetry(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	calls := 0
	fn := func(context.Context) error { calls++; return context.DeadlineExceeded }
	if err := Do(context.Background(), Config{Clock: fake}, fn); !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	err := Do(ctx, Config{Clock: fake}, func(context.Context) error { calls++; return nil })
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("pre-cancelled: err=%v calls=%d", err, calls)
	}
}

func TestRetry_ContextCancelledDuringWait(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cfg := Config{Clock: cancellingClock{cancel: cancel}}
	err := Do(ctx, cfg, func(context.Context) error { return errTransient })
	if !errors.Is(err, context.Canceled) || !errors.Is(err, errTransient) {
		t.Fatalf("err = %v", err)
	}
}

type cancellingClock struct{ cancel func() }

func (c cancellingClock) Now() time.Time { return time.Unix(0, 0) }
func (c cancellingClock) Sleep(ctx context.Context, _ time.Duration) error {
	c.cancel()
	return ctx.Err()
}

func TestRetry_DefaultsApplied(t *testing.T) {
	c := Config{}.withDefaults()
	if c.MaxAttempts != DefaultMaxAttempts || c.BaseDelay != DefaultBaseDelay || c.MaxDelay != DefaultMaxDelay ||
		c.Multiplier != DefaultMultiplier || c.Jitter != DefaultJitter || c.MaxRetryAfter != DefaultMaxRetryAfter ||
		c.Clock == nil || c.Rand == nil {
		t.Fatalf("defaults not applied: %+v", c)
	}
	for i := 0; i < 50; i++ {
		if d := c.backoff(1); d < DefaultBaseDelay/2 || d > DefaultBaseDelay {
			t.Fatalf("default backoff out of range: %v", d)
		}
	}
	if d := c.backoff(5000); d > DefaultMaxDelay {
		t.Fatalf("huge attempt not capped: %v", d)
	}
}

func TestRetry_RealClockPath(t *testing.T) {
	fn, calls := failTimes(1)
	cfg := Config{BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	if err := Do(context.Background(), cfg, fn); err != nil || *calls != 2 {
		t.Fatalf("err=%v calls=%d", err, *calls)
	}
}

func TestRetry_ParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"120", 120 * time.Second, true},
		{" 3 ", 3 * time.Second, true},
		{"0", 0, true},
		{"-5", 0, false},
		{"", 0, false},
		{"soon", 0, false},
		{now.Add(90 * time.Second).Format(http.TimeFormat), 90 * time.Second, true},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0, true},
		{"99999999999999999", time.Duration(1<<63 - 1), true},
	}
	for _, c := range cases {
		got, ok := ParseRetryAfter(c.in, now)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseRetryAfter(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}
