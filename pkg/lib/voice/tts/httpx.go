package tts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	maxResponseBytes   = 64 << 20
	defaultHTTPTimeout = 30 * time.Second
)

// HTTPDoer is the part of *http.Client the adapters use.
type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

var defaultHTTP = &http.Client{Timeout: defaultHTTPTimeout}

func httpClient(d HTTPDoer) HTTPDoer {
	if d == nil {
		return defaultHTTP
	}
	return d
}

// credential resolves one secret per call and registers it with the log
// redactor, so the value is never held beyond the request.
type credential struct {
	secrets ports.SecretResolver
	ref     string
}

func (c credential) value(ctx context.Context) (string, error) {
	v, err := c.secrets.Resolve(ctx, c.ref)
	if err != nil {
		return "", fmt.Errorf("tts: resolve credential %s: %w", c.ref, err)
	}
	redact.RegisterSecret(v)
	return v, nil
}

// post sends body and returns the response body of a 2xx answer. Any other
// status becomes a typed error that carries the status and, for 429 and 503,
// the Retry-After the vendor asked for. The vendor's body is never put in the
// error because it can echo the request text.
func post(ctx context.Context, c HTTPDoer, vendor, url string, header map[string]string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %v", ErrInvalidRequest, err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := httpClient(c).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s transport: %s", ErrVendor, vendor, redactURLError(err))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s read body: %s", ErrVendor, vendor, redactURLError(err))
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return data, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, afterHeader(fmt.Errorf("%w: %s returned 429", ErrRateLimited, vendor), resp)
	case resp.StatusCode >= 500:
		return nil, afterHeader(fmt.Errorf("%w: %s returned %d", ErrVendor, vendor, resp.StatusCode), resp)
	default:
		return nil, fmt.Errorf("%w: %s returned %d", ErrRejected, vendor, resp.StatusCode)
	}
}

func afterHeader(err error, resp *http.Response) error {
	if d, ok := retry.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
		return retry.AfterError(err, d)
	}
	return err
}

var urlInError = regexp.MustCompile(`https?://\S+`)

func redactURLError(err error) string {
	return redact.String(urlInError.ReplaceAllString(err.Error(), "<url>"))
}

// retriable reports whether the engine should try again.
func retriable(err error) bool {
	return errors.Is(err, ErrRateLimited) || errors.Is(err, ErrVendor)
}
