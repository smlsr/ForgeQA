package auth

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	// idleBucketAge is how long a bucket sits unused before it is dropped.
	idleBucketAge = 10 * time.Minute
	// sweepEvery is the number of requests between two sweeps of idle buckets.
	sweepEvery = 1024
)

type bucket struct {
	tokens float64
	last   time.Time
}

type limiter struct {
	mu      sync.Mutex
	rps     float64
	burst   float64
	clk     clock.Clock
	buckets map[string]*bucket
	calls   int
}

// RateLimit allows each subject rps requests per second, with a burst of
// ceil(rps) (at least 1), using a token bucket held in this process. An
// over-limit request is 429 {"code":"rate_limited"} with Retry-After in
// seconds. rps <= 0 turns the limit off. It must run after Bearer; a request
// without claims is not limited here.
func RateLimit(rps float64) func(http.Handler) http.Handler {
	return RateLimitWithClock(rps, clock.Real{})
}

// RateLimitWithClock is RateLimit with a clock, for tests.
func RateLimitWithClock(rps float64, clk clock.Clock) func(http.Handler) http.Handler {
	if rps <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	lim := &limiter{rps: rps, burst: math.Max(1, math.Ceil(rps)), clk: clk, buckets: map[string]*bucket{}}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFrom(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			who := claims.Subject
			if who == "" {
				who = "tenant:" + claims.TenantID
			}
			if wait, allowed := lim.take(claims.TenantID + "\x00" + who); !allowed {
				secs := max(1, int(math.Ceil(wait.Seconds())))
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				refuse(w, r, &claims, httpx.E(httpx.CodeRateLimited, "too many requests"), "rate_limited", nil, nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// take removes one token and reports the wait until the next one when none is left.
func (l *limiter) take(key string) (wait time.Duration, allowed bool) {
	now := l.clk.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.calls%sweepEvery == 0 {
		l.sweep(now)
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rps)
	b.last = now
	if b.tokens < 1 {
		return time.Duration((1 - b.tokens) / l.rps * float64(time.Second)), false
	}
	b.tokens--
	return 0, true
}

func (l *limiter) sweep(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) > idleBucketAge {
			delete(l.buckets, k)
		}
	}
}
