package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	apiVersion = "2022-11-28"
	// maxRateWait is the longest the adapter sleeps for a rate-limit window; a
	// longer wait is returned as ErrRateLimited so the stage can decide.
	maxRateWait = 60 * time.Second
	// maxBody caps what is read from one response.
	maxBody = 64 << 20

	resourceCore   = "core"
	resourceSearch = "search"
)

type request struct {
	method   string
	path     string
	query    url.Values
	body     any
	accept   string
	resource string
	// bearer overrides the adapter's credential (the App JWT when minting a token).
	bearer string
	// absolute is a full URL, used for the GraphQL endpoint.
	absolute string
}

type response struct {
	status int
	header http.Header
	body   []byte
}

type rateWindow struct {
	remaining int
	reset     time.Time
	known     bool
}

// APIError is a non-2xx answer. It matches ports.ErrNotFound on 404 and
// ports.ErrInvalid on 422.
type APIError struct {
	Op      string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("github: %s: http %d", e.Op, e.Status)
	}
	return fmt.Sprintf("github: %s: http %d: %s", e.Op, e.Status, e.Message)
}

// Is maps GitHub statuses onto the shared port errors.
func (e *APIError) Is(target error) bool {
	switch target {
	case ports.ErrNotFound:
		return e.Status == http.StatusNotFound
	case ports.ErrInvalid:
		return e.Status == http.StatusUnprocessableEntity
	}
	return false
}

func statusError(op string, r response) error {
	if r.status >= 200 && r.status < 300 {
		return nil
	}
	var m struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(r.body, &m)
	if r.status == http.StatusForbidden || r.status == http.StatusTooManyRequests {
		if rateExhausted(r.header) {
			return fmt.Errorf("%w: %s", ErrRateLimited, op)
		}
	}
	return &APIError{Op: op, Status: r.status, Message: truncate(m.Message, 200)}
}

func isStatus(err error, status int) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == status
}

func rateExhausted(h http.Header) bool {
	return h.Get("X-RateLimit-Remaining") == "0"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// escapeSegment escapes one path segment.
func escapeSegment(s string) string { return url.PathEscape(s) }

// escapePath escapes every segment of a slash-separated path and keeps the slashes.
func escapePath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func (a *Adapter) graphQLURL() string {
	if base, ok := strings.CutSuffix(a.cfg.BaseURL, "/api/v3"); ok {
		return base + "/api/graphql"
	}
	return a.cfg.BaseURL + "/graphql"
}

// call sends an authenticated request. It waits for an exhausted rate-limit
// window to reopen (up to maxRateWait), retries once when the installation
// token was revoked, and records the window GitHub reports.
func (a *Adapter) call(ctx context.Context, r request) (response, error) {
	if r.resource == "" {
		r.resource = resourceCore
	}
	retriedAuth, retriedRate := false, false
	for {
		if err := a.waitWindow(ctx, r.resource); err != nil {
			return response{}, err
		}
		tok, err := a.bearer(ctx)
		if err != nil {
			return response{}, err
		}
		r.bearer = tok
		resp, err := a.send(ctx, r)
		if err != nil {
			return response{}, err
		}
		a.recordWindow(r.resource, resp.header)
		switch {
		case resp.status == http.StatusUnauthorized && a.cfg.Auth == AuthApp && !retriedAuth:
			retriedAuth = true
			a.dropToken()
			continue
		case (resp.status == http.StatusForbidden || resp.status == http.StatusTooManyRequests) && !retriedRate:
			if wait, ok := retryAfterSeconds(resp.header); ok && wait <= maxRateWait {
				retriedRate = true
				if err := a.clock.Sleep(ctx, wait); err != nil {
					return response{}, err
				}
				continue
			}
			if rateExhausted(resp.header) {
				retriedRate = true
				if err := a.waitWindow(ctx, r.resource); err != nil {
					return response{}, err
				}
				continue
			}
		}
		return resp, nil
	}
}

// send performs one request with the credential in r.bearer, without any retry
// policy of its own beyond the shared HTTP client's.
func (a *Adapter) send(ctx context.Context, r request) (response, error) {
	target := r.absolute
	if target == "" {
		target = a.cfg.BaseURL + r.path
	}
	u, err := url.Parse(target)
	if err != nil {
		return response{}, fmt.Errorf("github: bad request url: %w", err)
	}
	if len(r.query) > 0 {
		u.RawQuery = r.query.Encode()
	}
	var body io.Reader
	if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			return response{}, fmt.Errorf("github: encode request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, r.method, u.String(), body)
	if err != nil {
		return response{}, fmt.Errorf("github: build request: %w", err)
	}
	accept := r.accept
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "forge-qa")
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+r.bearer)
	}
	res, err := a.http.Do(req)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return response{}, fmt.Errorf("github: read response: %w", err)
	}
	return response{status: res.StatusCode, header: res.Header, body: b}, nil
}

func (a *Adapter) limitKey(resource string) string { return a.authKey + "|" + resource }

func (a *Adapter) recordWindow(resource string, h http.Header) {
	rem, err1 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, err2 := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if err1 != nil || err2 != nil {
		return
	}
	a.shared.mu.Lock()
	a.shared.limits[a.limitKey(resource)] = rateWindow{remaining: rem, reset: time.Unix(reset, 0), known: true}
	a.shared.mu.Unlock()
}

// waitWindow sleeps until the rate-limit window of resource reopens when the
// last response said it was spent, or returns ErrRateLimited when that is too far away.
func (a *Adapter) waitWindow(ctx context.Context, resource string) error {
	a.shared.mu.Lock()
	w := a.shared.limits[a.limitKey(resource)]
	a.shared.mu.Unlock()
	if !w.known || w.remaining > 0 {
		return nil
	}
	wait := w.reset.Sub(a.clock.Now())
	if wait <= 0 {
		a.shared.mu.Lock()
		delete(a.shared.limits, a.limitKey(resource))
		a.shared.mu.Unlock()
		return nil
	}
	if wait > maxRateWait {
		return fmt.Errorf("%w: %s window reopens in %s", ErrRateLimited, resource, wait.Round(time.Second))
	}
	lg := log.FromCtx(ctx)
	lg.Info().Str("resource", resource).Dur("wait", wait).Msg("github_rate_limit_wait")
	if err := a.clock.Sleep(ctx, wait+time.Second); err != nil {
		return err
	}
	a.shared.mu.Lock()
	delete(a.shared.limits, a.limitKey(resource))
	a.shared.mu.Unlock()
	return nil
}

// getJSON GETs path and decodes a 2xx body into out.
func (a *Adapter) getJSON(ctx context.Context, op, path string, query url.Values, out any) error {
	resp, err := a.call(ctx, request{method: http.MethodGet, path: path, query: query})
	if err != nil {
		return err
	}
	if err := statusError(op, resp); err != nil {
		return err
	}
	if err := json.Unmarshal(resp.body, out); err != nil {
		return fmt.Errorf("github: %s: decode response: %w", op, err)
	}
	return nil
}

// pages walks a list endpoint 100 items at a time until a short page or maxPages.
func (a *Adapter) pages(ctx context.Context, op, path string, query url.Values, maxPages int, each func(raw json.RawMessage) (stop bool, err error)) error {
	const perPage = 100
	for page := 1; page <= maxPages; page++ {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("per_page", strconv.Itoa(perPage))
		q.Set("page", strconv.Itoa(page))
		var items []json.RawMessage
		if err := a.getJSON(ctx, op, path, q, &items); err != nil {
			return err
		}
		for _, it := range items {
			stop, err := each(it)
			if err != nil || stop {
				return err
			}
		}
		if len(items) < perPage {
			return nil
		}
	}
	return nil
}
