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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	acceptJSON  = "application/vnd.github+json"
	acceptRaw   = "application/vnd.github.raw+json"
	acceptPatch = "application/vnd.github.patch"
	acceptSHA   = "application/vnd.github.sha"
	apiVersion  = "2022-11-28"
	userAgent   = "forge-qa-connector"

	maxPages      = 20
	maxBodyBytes  = 64 << 20
	maxErrMessage = 300
)

// APIError is a GitHub response outside 2xx. It matches ports.ErrNotFound on
// 404, ports.ErrInvalid on 400 and 422 and ports.ErrConflict on 409.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return "github: http status " + strconv.Itoa(e.Status)
	}
	return "github: http status " + strconv.Itoa(e.Status) + ": " + e.Message
}

// Is maps the HTTP status onto the port sentinels.
func (e *APIError) Is(target error) bool {
	switch target {
	case ports.ErrNotFound:
		return e.Status == http.StatusNotFound
	case ports.ErrInvalid:
		return e.Status == http.StatusBadRequest || e.Status == http.StatusUnprocessableEntity
	case ports.ErrConflict:
		return e.Status == http.StatusConflict
	}
	return false
}

// RateLimitError means GitHub refused a call because a limit is spent. ResetAt
// is when the budget returns; it is the zero time when the response said only
// "retry after".
type RateLimitError struct {
	Resource string
	ResetAt  time.Time
	Retry    time.Duration
}

func (e *RateLimitError) Error() string {
	return "github: rate limit reached for " + e.Resource
}

type response struct {
	status int
	header http.Header
	body   []byte
}

type limitState struct {
	remaining int
	reset     time.Time
}

func statusErr(resp *http.Response, body []byte) error {
	msg := apiMessage(body)
	if rl := rateLimited(resp, msg); rl != nil {
		return rl
	}
	return &APIError{Status: resp.StatusCode, Message: msg}
}

func apiMessage(body []byte) string {
	var m struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	msg := m.Message
	for _, e := range m.Errors {
		if e.Message != "" {
			msg += "; " + e.Message
		}
	}
	msg = redact.String(msg)
	if len(msg) > maxErrMessage {
		msg = msg[:maxErrMessage]
	}
	return msg
}

func rateLimited(resp *http.Response, msg string) *RateLimitError {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return nil
	}
	rl := &RateLimitError{Resource: resp.Header.Get("X-RateLimit-Resource")}
	if rl.Resource == "" {
		rl.Resource = "core"
	}
	switch {
	case resp.Header.Get("X-RateLimit-Remaining") == "0":
		if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			rl.ResetAt = time.Unix(s, 0)
		}
		return rl
	case resp.Header.Get("Retry-After") != "" || strings.Contains(strings.ToLower(msg), "rate limit"):
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			rl.Retry = time.Duration(s) * time.Second
		}
		return rl
	}
	return nil
}

func (a *Adapter) noteLimits(h http.Header) {
	rem, err := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	if err != nil {
		return
	}
	reset, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if err != nil {
		return
	}
	res := h.Get("X-RateLimit-Resource")
	if res == "" {
		res = "core"
	}
	a.mu.Lock()
	a.limits[res] = limitState{remaining: rem, reset: time.Unix(reset, 0)}
	a.mu.Unlock()
}

func (a *Adapter) limit(resource string) (limitState, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.limits[resource]
	return s, ok
}

type request struct {
	method string
	path   string // relative to the base URL, or an absolute URL (pagination)
	query  url.Values
	accept string
	body   any
	url    string // overrides base+path (GraphQL)
}

func (a *Adapter) endpoint(r request) string {
	switch {
	case r.url != "":
		return r.url
	case strings.HasPrefix(r.path, "http://") || strings.HasPrefix(r.path, "https://"):
		return r.path
	}
	u := a.cfg.BaseURL + r.path
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	return u
}

// send performs one call and returns the response whatever its status. A 401
// with a cached App token is retried once with a fresh token.
func (a *Adapter) send(ctx context.Context, r request) (response, error) {
	var payload []byte
	if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			return response{}, err
		}
		payload = b
	}
	for attempt := 0; ; attempt++ {
		tok, err := a.auth.Token(ctx)
		if err != nil {
			return response{}, err
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, r.method, a.endpoint(r), rd)
		if err != nil {
			return response{}, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		accept := r.accept
		if accept == "" {
			accept = acceptJSON
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("X-GitHub-Api-Version", apiVersion)
		req.Header.Set("User-Agent", userAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := a.http.Do(req)
		if err != nil {
			return response{}, err
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
		_ = resp.Body.Close()
		if rerr != nil {
			return response{}, fmt.Errorf("github: read response: %w", rerr)
		}
		a.noteLimits(resp.Header)
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			a.auth.Invalidate()
			continue
		}
		return response{status: resp.StatusCode, header: resp.Header, body: body}, nil
	}
}

func (r response) err() error {
	if r.status >= 200 && r.status < 300 {
		return nil
	}
	return statusErr(&http.Response{StatusCode: r.status, Header: r.header}, r.body)
}

// call sends r and decodes a 2xx JSON body into out (nil to ignore it).
func (a *Adapter) call(ctx context.Context, r request, out any) (response, error) {
	resp, err := a.send(ctx, r)
	if err != nil {
		return resp, err
	}
	if err := resp.err(); err != nil {
		return resp, err
	}
	if out != nil && len(resp.body) > 0 {
		if err := json.Unmarshal(resp.body, out); err != nil {
			return resp, fmt.Errorf("github: decode %s %s: %w", r.method, r.path, err)
		}
	}
	return resp, nil
}

// pages follows the Link rel="next" chain of a list endpoint and hands every
// page body to each.
func (a *Adapter) pages(ctx context.Context, r request, each func(body []byte) (stop bool, err error)) error {
	if r.query == nil {
		r.query = url.Values{}
	}
	if r.query.Get("per_page") == "" {
		r.query.Set("per_page", "100")
	}
	for i := 0; i < maxPages; i++ {
		resp, err := a.call(ctx, r, nil)
		if err != nil {
			return err
		}
		stop, err := each(resp.body)
		if err != nil || stop {
			return err
		}
		next := nextLink(resp.header.Get("Link"))
		if next == "" {
			return nil
		}
		r = request{method: r.method, path: next, accept: r.accept}
	}
	return nil
}

// nextLink extracts the rel="next" URL of a Link header.
func nextLink(h string) string {
	for _, part := range strings.Split(h, ",") {
		segs := strings.Split(part, ";")
		if len(segs) < 2 {
			continue
		}
		for _, s := range segs[1:] {
			if strings.TrimSpace(s) == `rel="next"` {
				return strings.Trim(strings.TrimSpace(segs[0]), "<>")
			}
		}
	}
	return ""
}

func escapePath(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func (a *Adapter) repoPath(suffix string) string {
	return "/repos/" + url.PathEscape(a.cfg.Owner) + "/" + url.PathEscape(a.cfg.Repo) + suffix
}

func isStatus(err error, status int) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == status
}
