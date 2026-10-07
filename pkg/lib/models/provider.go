package models

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// Call is one provider request, after routing and JSON-mode preparation.
type Call struct {
	// Model is the provider's model id (Route.Model).
	Model       string
	System      string
	Messages    []common.ModelMessage
	MaxTokens   int
	Temperature float64
	// JSONMode asks for a JSON document. A provider that cannot enforce a
	// schema natively still sets its JSON switch, if it has one.
	JSONMode bool
	// Schema is the inline JSON Schema text. It is set only when the provider
	// reports NativeJSON; otherwise the router has put the schema in System.
	Schema string
	// PromptHash identifies the original request (see PromptHash) so the mock
	// can key fixtures on it across retries.
	PromptHash string
	// Attempt is 1 for the first call of a Complete and 2 for the JSON retry.
	Attempt int
}

// Result is what a provider returns for one completion.
type Result struct {
	Text      string
	TokensIn  int
	TokensOut int
}

// EmbedResult is what a provider returns for one embedding call.
type EmbedResult struct {
	Vectors  [][]float32
	TokensIn int
}

// Provider is one vendor adapter. Implementations never log or retain the
// request or the response body.
type Provider interface {
	// Name is the provider name a Route carries.
	Name() string
	// NativeJSON reports whether the provider enforces Call.Schema itself.
	NativeJSON() bool
	// Complete runs one completion. It returns an error satisfying
	// ErrRateLimited, ErrProviderUnavailable or ErrProviderRejected for HTTP failures.
	Complete(ctx context.Context, rt Route, call Call) (Result, error)
	// Embed returns one vector per text, or ErrUnsupported.
	Embed(ctx context.Context, rt Route, texts []string) (EmbedResult, error)
}

// PromptHash is the sha256 of the logical model, system prompt and messages of
// a request. The mock provider and fakes.Models key their fixtures on it; the
// prompt text itself is never stored.
func PromptHash(req common.ModelRequest) string {
	h := sha256.New()
	h.Write([]byte(req.Logical))
	h.Write([]byte{0})
	h.Write([]byte(req.System))
	for _, m := range req.Messages {
		h.Write([]byte{0})
		h.Write([]byte(m.Role))
		h.Write([]byte{0})
		h.Write([]byte(m.Content))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// HTTPConfig is what the HTTP adapters share.
type HTTPConfig struct {
	// Endpoint is the base URL, without a trailing slash.
	Endpoint string
	// KeyRef is a secret reference (store:model, env:NAME); empty sends no credentials.
	KeyRef string
	// Secrets resolves KeyRef at call time.
	Secrets ports.SecretResolver
	// Client is the HTTP client. Nil means a client with a 120 s timeout.
	Client *http.Client
	// Clock stamps Retry-After parsing. Nil means clock.Real.
	Clock clock.Clock
	// APIVersion is the azure api-version or the anthropic-version header.
	APIVersion string
}

const maxResponseBytes = 16 << 20

func (c HTTPConfig) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: 120 * time.Second}
}

func (c HTTPConfig) now() time.Time {
	if c.Clock != nil {
		return c.Clock.Now()
	}
	return time.Now()
}

func (c HTTPConfig) key(ctx context.Context) (string, error) {
	if c.KeyRef == "" {
		return "", nil
	}
	if c.Secrets == nil {
		return "", fmt.Errorf("models: no secret resolver for %q", c.KeyRef)
	}
	v, err := c.Secrets.Resolve(ctx, c.KeyRef)
	if err != nil {
		return "", fmt.Errorf("models: resolve model api key: %w", err)
	}
	redact.RegisterSecret(v)
	return v, nil
}

func (c HTTPConfig) url(path string) string { return strings.TrimRight(c.Endpoint, "/") + path }

// post sends body as JSON and decodes a 2xx answer into out. A 429 returns an
// error that satisfies ErrRateLimited and carries Retry-After; any other
// non-2xx status returns a statusError without the response body.
func (c HTTPConfig) post(ctx context.Context, provider, url string, header map[string]string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("models: encode %s request: %w", provider, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("models: build %s request: %w", provider, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := c.client().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s request failed", ErrProviderUnavailable, provider)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		after, _ := retry.ParseRetryAfter(resp.Header.Get("Retry-After"), c.now())
		return &rateLimitError{provider: provider, after: after}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		return &statusError{provider: provider, status: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("%w: %s answered a body that is not the expected JSON", ErrProviderUnavailable, provider)
	}
	return nil
}
