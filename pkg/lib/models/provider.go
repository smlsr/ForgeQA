package models

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// ChatRequest is one completion as a provider adapter sees it.
type ChatRequest struct {
	// Logical is the logical model name; bifrost passes it through as the model.
	Logical string
	// Model is the vendor model id from the route.
	Model string
	// System is the system prompt.
	System string
	// Messages are the user and assistant turns.
	Messages []common.ModelMessage
	// JSONSchema is the schema text the answer must satisfy, empty for free text.
	// An adapter that has a structured-output mode uses it; the others append
	// SchemaInstructions to the system prompt.
	JSONSchema string
	// MaxTokens caps the completion; always positive.
	MaxTokens int
	// Temperature is nil when the provider default applies.
	Temperature *float64
}

// ChatResult is what a provider returned.
type ChatResult struct {
	Text      string
	TokensIn  int
	TokensOut int
}

// EmbedRequest asks for one vector per text.
type EmbedRequest struct {
	Logical string
	Model   string
	Texts   []string
}

// EmbedResult is the vectors and the prompt tokens they cost.
type EmbedResult struct {
	Vectors  [][]float32
	TokensIn int
}

// Provider is one vendor behind the router. An adapter holds no prompt state
// and returns *StatusError for a non-2xx answer.
type Provider interface {
	// Name is the provider name, a value of Providers.
	Name() string
	// Chat runs one completion.
	Chat(ctx context.Context, req ChatRequest) (ChatResult, error)
	// Embed returns one vector per text, or ErrUnsupported.
	Embed(ctx context.Context, req EmbedRequest) (EmbedResult, error)
}

// SchemaInstructions returns system with the schema appended, for providers
// without a structured-output mode.
func SchemaInstructions(system, schema string) string {
	if schema == "" {
		return system
	}
	const lead = "Reply with a single JSON document and nothing else: no prose, no code fences. It must validate against this JSON Schema:\n"
	if strings.TrimSpace(system) == "" {
		return lead + schema
	}
	return system + "\n\n" + lead + schema
}

const maxResponseBytes = 32 << 20

// httpClient carries what the HTTP adapters share: a client, the endpoint and
// the per-call credential lookup.
type httpClient struct {
	name   string
	client *http.Client
	base   string
	key    func(ctx context.Context) (string, error)
	clk    clock.Clock
}

// do sends body as JSON to base+path and decodes a 2xx answer into out. A
// non-2xx answer returns *StatusError; the answer body is discarded unread.
func (h *httpClient) do(ctx context.Context, path string, headers map[string]string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%w: encode request: %v", ErrProvider, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: build request: %v", ErrProvider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &transportError{provider: h.name}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		se := &StatusError{Provider: h.name, Status: resp.StatusCode}
		if ra, ok := retry.ParseRetryAfter(resp.Header.Get("Retry-After"), h.clk.Now()); ok {
			se.RetryAfter = ra
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return se
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w: %s sent an unreadable answer", ErrProvider, h.name)
	}
	return nil
}

// secret resolves the API key for one call, "" when no credential is set.
func (h *httpClient) secret(ctx context.Context) (string, error) {
	if h.key == nil {
		return "", nil
	}
	return h.key(ctx)
}

// transportError is a connection failure. Its text names only the provider:
// the underlying error can carry the request URL and, behind a proxy, more.
type transportError struct{ provider string }

func (e *transportError) Error() string {
	return fmt.Sprintf("models: %s unreachable", e.provider)
}

// retryable reports whether a provider error is worth another attempt: 429,
// 5xx and connection failures.
func retryable(err error) bool {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status == http.StatusTooManyRequests || se.Status >= 500
	}
	var te *transportError
	return errors.As(err, &te)
}

// withRetryAfter wraps a 429 or 503 so the retry loop waits for the provider's Retry-After.
func withRetryAfter(err error) error {
	var se *StatusError
	if errors.As(err, &se) && se.RetryAfter > 0 {
		return retry.AfterError(err, se.RetryAfter)
	}
	return err
}

// classify turns the error that ended the retry loop into the sentinel callers match.
func classify(err error) error {
	var se *StatusError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrUnsupported), errors.Is(err, ErrNotConfigured), errors.Is(err, ErrNoFixture):
		return err
	case errors.As(err, &se) && se.Status == http.StatusTooManyRequests:
		return fmt.Errorf("%w: %s: %v", ErrRateLimited, se.Provider, err)
	case errors.Is(err, ErrProvider):
		return err
	default:
		return fmt.Errorf("%w: %v", ErrProvider, err)
	}
}

// backoff is the retry plan of provider calls: three attempts, which is what
// "after 3 consecutive 429s" means.
func backoff(clk clock.Clock) retry.Config {
	return retry.Config{
		MaxAttempts: 3,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    30 * time.Second,
		RetryIf:     retryable,
		Clock:       clk,
	}
}
