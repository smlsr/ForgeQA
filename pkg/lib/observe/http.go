package observe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	maxBody        = 8 << 20
	defaultTimeout = 15 * time.Second
)

// HTTPConfig is what the Loki, Datadog and Prometheus adapters share.
type HTTPConfig struct {
	// BaseURL is the server root, for example http://loki:3100.
	BaseURL string
	// Headers are added to every request (authentication). Their values are never logged or put in errors.
	Headers map[string]string
	// Client is the HTTP client. Default has a 15 s timeout.
	Client *http.Client
}

func (c HTTPConfig) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: defaultTimeout}
}

func (c HTTPConfig) endpoint(path string, q url.Values) (string, error) {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		return "", fmt.Errorf("%w: base url is not configured", ErrRejected)
	}
	u := base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u, nil
}

// do sends req and returns the body of a 2xx answer. Failures wrap ErrUnreachable
// (no answer, 5xx, 429), ErrUnauthorized (401, 403) or ErrRejected (other 4xx).
func (c HTTPConfig) do(req *http.Request, source Source) ([]byte, error) {
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%w: %s: %s", ErrUnreachable, source, redact.String(err.Error()))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: reading the answer: %s", ErrUnreachable, source, redact.String(err.Error()))
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return body, nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%w: %s answered %d", ErrUnauthorized, source, resp.StatusCode)
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: %s answered %d", ErrUnreachable, source, resp.StatusCode)
	default:
		return nil, fmt.Errorf("%w: %s answered %d: %s", ErrRejected, source, resp.StatusCode, snippet(body))
	}
}

func (c HTTPConfig) get(ctx context.Context, source Source, path string, q url.Values) ([]byte, error) {
	u, err := c.endpoint(path, q)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrRejected, source, err)
	}
	return c.do(req, source)
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return redact.String(s)
}

func unixNano(t time.Time) string {
	return fmt.Sprintf("%d", t.UnixNano())
}
