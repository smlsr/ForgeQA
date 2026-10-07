package gitlab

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

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	perPage      = "100"
	maxPages     = 200
	maxBodyBytes = 32 << 20
	maxErrText   = 200
)

// apiError is a non-2xx answer. It unwraps to the port sentinel for its status.
type apiError struct {
	op     string
	status int
	msg    string
}

func (e *apiError) Error() string {
	if e.msg == "" {
		return fmt.Sprintf("gitlab: %s: http %d", e.op, e.status)
	}
	return fmt.Sprintf("gitlab: %s: http %d: %s", e.op, e.status, e.msg)
}

func (e *apiError) Unwrap() error {
	switch e.status {
	case http.StatusNotFound:
		return ports.ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuth
	case http.StatusConflict:
		return ports.ErrConflict
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return ports.ErrInvalid
	}
	return nil
}

func newAPIError(op string, resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &apiError{op: op, status: resp.StatusCode, msg: errorMessage(b)}
}

// errorMessage extracts GitLab's message or error field, which is a string, a
// list or an object, and bounds it.
func errorMessage(b []byte) string {
	var v struct {
		Message json.RawMessage `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(b, &v) != nil {
		return ""
	}
	raw := v.Message
	if len(raw) == 0 {
		raw = v.Error
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = string(raw)
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxErrText {
		s = s[:maxErrText] + "..."
	}
	return s
}

// send issues one request. A body is sent as JSON. The caller closes the
// response body.
func (a *Adapter) send(ctx context.Context, method, rawURL string, body any) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("gitlab: encode request: %w", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return nil, fmt.Errorf("gitlab: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+a.token.Reveal())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "forge-qa-gitlab-connector")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return a.http.Do(req)
}

// call sends a request and decodes a 2xx JSON answer into out (nil to discard).
// It returns the response headers for pagination.
func (a *Adapter) call(ctx context.Context, op, method, rawURL string, body, out any) (http.Header, error) {
	resp, err := a.send(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, newAPIError(op, resp)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes))
		return resp.Header, nil
	}
	b, err := readBounded(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %s: %w", op, err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return nil, fmt.Errorf("gitlab: %s: decode answer: %w", op, err)
	}
	return resp.Header, nil
}

func readBounded(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBodyBytes {
		return nil, fmt.Errorf("answer exceeds %d bytes", maxBodyBytes)
	}
	return b, nil
}

// getRaw returns the body of a 2xx answer as is.
func (a *Adapter) getRaw(ctx context.Context, op, rawURL string) ([]byte, error) {
	resp, err := a.send(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, newAPIError(op, resp)
	}
	b, err := readBounded(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %s: %w", op, err)
	}
	return b, nil
}

// listAll follows X-Next-Page until the last page.
func listAll[T any](ctx context.Context, a *Adapter, op, path string, q url.Values) ([]T, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("per_page", perPage)
	var out []T
	page := "1"
	for i := 0; i < maxPages; i++ {
		q.Set("page", page)
		var items []T
		h, err := a.call(ctx, op, http.MethodGet, a.projectURL(path, q), nil, &items)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		next := h.Get("X-Next-Page")
		if next == "" {
			return out, nil
		}
		if n, err := strconv.Atoi(next); err != nil || n <= 0 {
			return out, nil
		}
		page = next
	}
	return out, nil
}

// asAPIError returns the apiError in err's chain.
func asAPIError(err error) (*apiError, bool) {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
