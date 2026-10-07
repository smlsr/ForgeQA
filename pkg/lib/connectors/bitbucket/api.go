package bitbucket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// ErrUnauthorized means Bitbucket refused the credential (401 or 403).
var ErrUnauthorized = errors.New("bitbucket: unauthorized")

const (
	maxBody    = 32 << 20
	maxPages   = 50
	maxMessage = 200
)

// HTTPError is a non-2xx answer. Path never carries the query string.
type HTTPError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (e *HTTPError) Error() string {
	s := fmt.Sprintf("bitbucket: %s %s: status %d", e.Method, e.Path, e.Status)
	if e.Message != "" {
		s += ": " + e.Message
	}
	return s
}

// Unwrap maps the status onto the shared sentinel errors of the ports.
func (e *HTTPError) Unwrap() error {
	switch e.Status {
	case http.StatusNotFound:
		return ports.ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	case http.StatusConflict:
		return ports.ErrConflict
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return ports.ErrInvalid
	}
	return nil
}

// api is the thin HTTP layer shared by the Cloud and Data Center backends.
type api struct {
	hc   *connectors.HTTPClient
	base string
	auth func(*http.Request)
}

func (a *api) request(ctx context.Context, method, rawURL string, body any, accept string) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("bitbucket: encode request: %w", err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return nil, fmt.Errorf("%w: bitbucket: build request: %v", ports.ErrInvalid, redact.String(err.Error()))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accept == "" {
		accept = "application/json"
	}
	req.Header.Set("Accept", accept)
	a.auth(req)
	return req, nil
}

// send performs one call and returns the body of a 2xx answer.
func (a *api) send(ctx context.Context, method, rawURL string, body any, accept string) ([]byte, http.Header, error) {
	req, err := a.request(ctx, method, rawURL, body, accept)
	if err != nil {
		return nil, nil, err
	}
	resp, err := a.hc.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, nil, fmt.Errorf("bitbucket: read %s %s: %w", method, req.URL.Path, err)
	}
	if len(data) > maxBody {
		return nil, nil, fmt.Errorf("%w: bitbucket: response of %s exceeds %d bytes", ports.ErrInvalid, req.URL.Path, maxBody)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, nil, &HTTPError{Method: method, Path: req.URL.Path, Status: resp.StatusCode, Message: apiMessage(data)}
	}
	return data, resp.Header, nil
}

// json sends body (nil for none) and decodes a JSON answer into out (nil to discard it).
func (a *api) json(ctx context.Context, method, rawURL string, body, out any) error {
	data, _, err := a.send(ctx, method, rawURL, body, "")
	if err != nil {
		return err
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("bitbucket: decode answer of %s %s: %w", method, redact.String(pathOf(rawURL)), err)
	}
	return nil
}

func (a *api) get(ctx context.Context, rawURL string, out any) error {
	return a.json(ctx, http.MethodGet, rawURL, nil, out)
}

func (a *api) sameHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	b, berr := url.Parse(a.base)
	return err == nil && berr == nil && strings.EqualFold(u.Host, b.Host)
}

func pathOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		return u.Path
	}
	return ""
}

// apiMessage extracts the vendor's error text from Cloud ({"error":{"message"}})
// and Data Center ({"errors":[{"message"}]}) bodies, redacted and bounded.
func apiMessage(data []byte) string {
	var v struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	msg := ""
	if json.Unmarshal(data, &v) == nil {
		msg = v.Error.Message
		if msg == "" && len(v.Errors) > 0 {
			msg = v.Errors[0].Message
		}
	}
	msg = redact.String(strings.TrimSpace(msg))
	if len(msg) > maxMessage {
		msg = msg[:maxMessage]
	}
	return msg
}

// escPath escapes each segment of a repository path and keeps the slashes.
func escPath(p string) string {
	p = strings.Trim(p, "/")
	if p == "" || p == "." {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func notFound(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ports.ErrNotFound}, args...)...)
}
