package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

// SignatureHeader carries the hex HMAC-SHA256 of the request body on the
// generic webhook channel.
const SignatureHeader = "X-Forge-QA-Signature"

// Message is a rendered notification.
type Message struct {
	Event   string
	Subject string
	// Body is the JSON document for slack, teams and webhook, and the HTML
	// part for email.
	Body []byte
	// Text is the plain-text part of an email.
	Text string
}

// Adapter delivers a Message to one kind of destination. target is the
// resolved secret of the row's target_ref. A returned error is retried unless
// it is permanent (see Permanent).
type Adapter interface {
	Channel() string
	Deliver(ctx context.Context, target string, m Message) error
}

type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// Permanent marks err as not worth retrying (a 4xx answer, a bad address).
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err}
}

func retryable(err error) bool {
	var p permanentError
	return !errors.As(err, &p)
}

// Sign returns the lowercase hex HMAC-SHA256 of body under secret, the value
// of SignatureHeader.
func Sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature reports whether signature is Sign(body, secret), in constant time.
func VerifySignature(body []byte, secret, signature string) bool {
	return hmac.Equal([]byte(Sign(body, secret)), []byte(signature))
}

// httpPoster sends JSON to a webhook URL and classifies the answer.
type httpPoster struct {
	client *http.Client
	clock  clock.Clock
}

func (p httpPoster) post(ctx context.Context, target string, body []byte, headers map[string]string) error {
	if err := validHTTPURL(target); err != nil {
		return Permanent(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return Permanent(fmt.Errorf("build request: %w", err))
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // the URL is a secret: keep it out of the error
		}
		return fmt.Errorf("post: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		err := fmt.Errorf("post: status %d", resp.StatusCode)
		if d, ok := retry.ParseRetryAfter(resp.Header.Get("Retry-After"), p.clock.Now()); ok {
			return retry.AfterError(err, d)
		}
		return err
	default:
		return Permanent(fmt.Errorf("post: status %d", resp.StatusCode))
	}
}

type slackAdapter struct{ poster httpPoster }

func (slackAdapter) Channel() string { return ChannelSlack }

func (a slackAdapter) Deliver(ctx context.Context, target string, m Message) error {
	return a.poster.post(ctx, target, m.Body, nil)
}

type teamsAdapter struct{ poster httpPoster }

func (teamsAdapter) Channel() string { return ChannelTeams }

func (a teamsAdapter) Deliver(ctx context.Context, target string, m Message) error {
	return a.poster.post(ctx, target, m.Body, nil)
}

type webhookAdapter struct {
	poster    httpPoster
	secrets   ports.SecretResolver
	secretRef string
}

func (webhookAdapter) Channel() string { return ChannelWebhook }

func (a webhookAdapter) Deliver(ctx context.Context, target string, m Message) error {
	secret, err := resolveSecret(ctx, a.secrets, a.secretRef)
	if err != nil {
		return Permanent(fmt.Errorf("webhook signing secret: %w", err))
	}
	return a.poster.post(ctx, target, m.Body, map[string]string{SignatureHeader: Sign(m.Body, secret)})
}

// resolveSecret resolves ref and registers the value with the redactor so it
// can never appear in a log line or a rendered body.
func resolveSecret(ctx context.Context, r ports.SecretResolver, ref string) (string, error) {
	v, err := r.Resolve(ctx, ref)
	if err != nil {
		return "", err
	}
	redact.RegisterSecret(v)
	return v, nil
}

const defaultHTTPTimeout = 10 * time.Second
