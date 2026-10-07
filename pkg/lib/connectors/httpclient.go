package connectors

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// Defaults applied to zero-valued HTTPOptions fields.
const (
	DefaultHTTPTimeout     = 30 * time.Second
	DefaultHTTPMaxAttempts = 4
	DefaultHTTPBaseDelay   = 500 * time.Millisecond
	DefaultRatePerSecond   = 10.0
	DefaultBurst           = 10

	// SpanModule is the OTel module of the egress span.
	SpanModule = "connectors"
	spanName   = "connector.http"
)

// HTTPOptions tunes NewHTTPClient. The zero value is usable.
type HTTPOptions struct {
	// Transport carries the requests. Nil means http.DefaultTransport; tests pass
	// an httptest server's transport or a go-vcr recorder.
	Transport http.RoundTripper
	// Timeout bounds one attempt, response headers and body included.
	Timeout time.Duration
	// MaxAttempts is the total number of tries per call, the first included.
	MaxAttempts int
	// BaseDelay is the first backoff; Retry-After raises it when larger.
	BaseDelay time.Duration
	// Clock supplies Now and Sleep for backoff and rate limiting. Nil is the wall clock.
	Clock clock.Clock
	// RatePerSecond is the sustained request rate per host. 0 selects
	// DefaultRatePerSecond and a negative value turns the limit off.
	RatePerSecond float64
	// Burst is how many requests a host takes at once. 0 selects DefaultBurst.
	Burst int
}

// HTTPClient is the HTTP client every connector uses. It adds a timeout, retries
// on 429 and 5xx (501 excepted) honouring Retry-After, a token-bucket limit per
// host, one OTel egress span per call and debug logs that never carry a header or
// a query string. Adapters are idempotent by marker or name, so every method is
// retried. It is safe for concurrent use.
type HTTPClient struct {
	hc      *http.Client
	max     int
	base    time.Duration
	clock   clock.Clock
	limiter *limiter
}

// NewHTTPClient returns a client configured by opts.
func NewHTTPClient(opts HTTPOptions) *HTTPClient {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultHTTPTimeout
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = DefaultHTTPMaxAttempts
	}
	if opts.BaseDelay <= 0 {
		opts.BaseDelay = DefaultHTTPBaseDelay
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	rate := opts.RatePerSecond
	if rate == 0 {
		rate = DefaultRatePerSecond
	}
	burst := opts.Burst
	if burst <= 0 {
		burst = DefaultBurst
	}
	return &HTTPClient{
		hc:      &http.Client{Transport: opts.Transport, Timeout: opts.Timeout},
		max:     opts.MaxAttempts,
		base:    opts.BaseDelay,
		clock:   opts.Clock,
		limiter: newLimiter(rate, burst, opts.Clock),
	}
}

type statusError struct{ status int }

func (e statusError) Error() string { return "connectors: http status " + strconv.Itoa(e.status) }

func retryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || (code >= 500 && code != http.StatusNotImplemented)
}

// Do sends req. A response whose status is still 429 or 5xx after the last
// attempt is returned as is, with a nil error, so the adapter can map it. The
// caller closes the body.
func (c *HTTPClient) Do(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	host := req.URL.Host
	ctx, span := otel.StartSpan(ctx, SpanModule, spanName, attribute.String(otel.AttrHTTPRoute, host))
	defer span.End()
	lg := log.FromCtx(ctx)
	start := c.clock.Now()

	body, err := bufferBody(req)
	if err != nil {
		otel.RecordFailure(span, err, "request_body")
		return nil, err
	}

	var (
		resp    *http.Response
		attempt int
	)
	cfg := retry.Config{
		MaxAttempts: c.max,
		BaseDelay:   c.base,
		Clock:       c.clock,
	}
	err = retry.Do(ctx, cfg, func(ctx context.Context) error {
		attempt++
		if err := c.limiter.wait(ctx, host); err != nil {
			return err
		}
		r := req.Clone(ctx)
		if body != nil {
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		res, err := c.hc.Do(r)
		if err != nil {
			return sanitize(err)
		}
		if !retryableStatus(res.StatusCode) || attempt >= c.max {
			resp = res
			return nil
		}
		wait, hasWait := retry.ParseRetryAfter(res.Header.Get("Retry-After"), c.clock.Now())
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
		_ = res.Body.Close()
		lg.Warn().Str("host", host).Int("status", res.StatusCode).Int("attempt", attempt).Msg("connector_http_retry")
		serr := error(statusError{res.StatusCode})
		if hasWait {
			serr = retry.AfterError(serr, wait)
		}
		return serr
	})
	elapsed := c.clock.Now().Sub(start)
	if err != nil {
		otel.RecordFailure(span, err, "http_transport")
		lg.Warn().Str("host", host).Str("method", req.Method).Int("attempts", attempt).Err(err).Msg("connector_http_failed")
		return nil, fmt.Errorf("connectors: %s %s: %w", req.Method, host, err)
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		code := "http_" + strconv.Itoa(resp.StatusCode)
		span.SetStatus(codes.Error, code)
		span.SetAttributes(attribute.String(otel.AttrErrorCode, code))
	}
	lg.Debug().Str("method", req.Method).Str("host", host).Str("path", req.URL.Path).
		Int("status", resp.StatusCode).Int("attempts", attempt).Int64("duration_ms", elapsed.Milliseconds()).Msg("connector_http")
	return resp, nil
}

func bufferBody(req *http.Request) ([]byte, error) {
	if req.Body == nil || req.Body == http.NoBody {
		return nil, nil
	}
	defer req.Body.Close()
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, fmt.Errorf("connectors: read request body: %w", err)
	}
	return b, nil
}

// sanitize drops the URL a *url.Error carries: it can hold a query token.
func sanitize(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// limiter is a token bucket per host driven by a clock, so a fake clock makes
// the limit deterministic.
type limiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	clock   clock.Clock
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(rate float64, burst int, c clock.Clock) *limiter {
	return &limiter{rate: rate, burst: float64(burst), clock: c, buckets: map[string]*bucket{}}
}

// wait takes one token for host, sleeping on the clock when the bucket is empty.
func (l *limiter) wait(ctx context.Context, host string) error {
	if l.rate < 0 {
		return nil
	}
	l.mu.Lock()
	now := l.clock.Now()
	b := l.buckets[host]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[host] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	b.tokens--
	var delay time.Duration
	if b.tokens < 0 {
		delay = time.Duration(-b.tokens / l.rate * float64(time.Second))
	}
	l.mu.Unlock()
	if delay <= 0 {
		return nil
	}
	return l.clock.Sleep(ctx, delay)
}
