package retry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// Defaults applied to zero-valued Config fields.
const (
	DefaultMaxAttempts   = 3
	DefaultBaseDelay     = 100 * time.Millisecond
	DefaultMaxDelay      = 30 * time.Second
	DefaultMultiplier    = 2.0
	DefaultJitter        = 0.5
	DefaultMaxRetryAfter = 5 * time.Minute
)

// Config tunes Do. The zero value is usable.
type Config struct {
	// MaxAttempts is the total number of calls, first try included.
	MaxAttempts int
	// BaseDelay is the wait before the second attempt.
	BaseDelay time.Duration
	// MaxDelay bounds every computed backoff, jitter included.
	MaxDelay time.Duration
	// Multiplier grows the wait per attempt.
	Multiplier float64
	// Jitter is the fraction of each wait that is randomised: the sleep is
	// uniform in [d*(1-Jitter), d]. 0 selects DefaultJitter; use a tiny value
	// such as 1e-9 for effectively none.
	Jitter float64
	// MaxRetryAfter bounds a server-requested delay.
	MaxRetryAfter time.Duration
	// RetryIf reports whether err is worth another attempt. Nil retries every
	// error except context cancellation.
	RetryIf func(error) bool
	// Clock supplies Sleep. Nil means clock.Real.
	Clock clock.Clock
	// Rand returns a float in [0,1). Nil uses math/rand/v2. Tests inject a
	// constant.
	Rand func() float64
}

func (c Config) withDefaults() Config {
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = DefaultMaxAttempts
	}
	if c.BaseDelay <= 0 {
		c.BaseDelay = DefaultBaseDelay
	}
	if c.MaxDelay <= 0 {
		c.MaxDelay = DefaultMaxDelay
	}
	if c.Multiplier < 1 {
		c.Multiplier = DefaultMultiplier
	}
	if c.Jitter <= 0 || c.Jitter > 1 {
		c.Jitter = DefaultJitter
	}
	if c.MaxRetryAfter <= 0 {
		c.MaxRetryAfter = DefaultMaxRetryAfter
	}
	if c.Clock == nil {
		c.Clock = clock.Real{}
	}
	if c.Rand == nil {
		c.Rand = rand.Float64
	}
	return c
}

// backoff returns the jittered wait after the failed attempt n (1-based).
func (c Config) backoff(n int) time.Duration {
	d := float64(c.BaseDelay) * math.Pow(c.Multiplier, float64(n-1))
	if d > float64(c.MaxDelay) || math.IsInf(d, 0) || math.IsNaN(d) {
		d = float64(c.MaxDelay)
	}
	d *= 1 - c.Jitter*(1-c.Rand())
	return time.Duration(d)
}

type afterError struct {
	err   error
	after time.Duration
}

func (e *afterError) Error() string             { return e.err.Error() }
func (e *afterError) Unwrap() error             { return e.err }
func (e *afterError) RetryAfter() time.Duration { return e.after }

// AfterError wraps err so that Do waits at least d before the next attempt.
// A nil err stays nil.
func AfterError(err error, d time.Duration) error {
	if err == nil {
		return nil
	}
	return &afterError{err: err, after: d}
}

// retryAfter returns the delay requested by the nearest AfterError in err.
func retryAfter(err error) (time.Duration, bool) {
	var ra interface{ RetryAfter() time.Duration }
	if errors.As(err, &ra) {
		return ra.RetryAfter(), true
	}
	return 0, false
}

// ParseRetryAfter reads a Retry-After header value: a number of seconds or an
// HTTP date, relative to now. It returns false for empty or malformed values.
// Negative results are clamped to zero.
func ParseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if secs, err := strconv.ParseInt(value, 10, 64); err == nil {
		if secs < 0 {
			return 0, false
		}
		if secs > int64(math.MaxInt64/int64(time.Second)) {
			return time.Duration(math.MaxInt64), true
		}
		return time.Duration(secs) * time.Second, true
	}
	t, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	if d := t.Sub(now); d > 0 {
		return d, true
	}
	return 0, true
}

// Do calls fn until it returns nil, RetryIf rejects the error, the attempts
// are used up or ctx ends. The error from the last attempt is returned,
// wrapped with the attempt count when the attempts ran out. When ctx ends
// during a wait the result joins ctx.Err() and the last error.
func Do(ctx context.Context, cfg Config, fn func(ctx context.Context) error) error {
	cfg = cfg.withDefaults()
	var err error
	for attempt := 1; ; attempt++ {
		if cerr := ctx.Err(); cerr != nil {
			return joinCtx(cerr, err)
		}
		err = fn(ctx)
		if err == nil {
			return nil
		}
		if !shouldRetry(cfg, err) {
			return err
		}
		if attempt >= cfg.MaxAttempts {
			return fmt.Errorf("retry: gave up after %d attempts: %w", attempt, err)
		}
		wait := cfg.backoff(attempt)
		if ra, ok := retryAfter(err); ok {
			ra = min(ra, cfg.MaxRetryAfter)
			wait = max(wait, ra)
		}
		if serr := cfg.Clock.Sleep(ctx, wait); serr != nil {
			return joinCtx(serr, err)
		}
	}
}

func shouldRetry(cfg Config, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return cfg.RetryIf == nil || cfg.RetryIf(err)
}

func joinCtx(ctxErr, last error) error {
	if last == nil {
		return ctxErr
	}
	return errors.Join(ctxErr, last)
}
