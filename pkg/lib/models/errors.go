package models

import (
	"errors"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	// ErrInvalidJSON means a schema request failed validation twice.
	ErrInvalidJSON = ports.ErrInvalidJSON
	// ErrBudgetExceeded means the run cannot afford the call.
	ErrBudgetExceeded = ports.ErrBudgetExceeded
	// ErrNoRoute means no route and no env default serves the logical model.
	ErrNoRoute = ports.ErrNoRoute
	// ErrInvalid means the request failed validation before any work was done.
	ErrInvalid = ports.ErrInvalid
	// ErrRateLimited means the provider answered 429 on every attempt.
	ErrRateLimited = errors.New("models: provider rate limited")
	// ErrProviderUnavailable means the provider failed with a 5xx or a network
	// error on every attempt.
	ErrProviderUnavailable = errors.New("models: provider unavailable")
	// ErrProviderRejected means the provider refused the request (4xx other than 429).
	ErrProviderRejected = errors.New("models: provider rejected the request")
	// ErrUnsupported means the provider cannot serve the operation, for example
	// embeddings on anthropic.
	ErrUnsupported = errors.New("models: operation not supported by provider")
)

// rateLimitError carries the provider's Retry-After.
type rateLimitError struct {
	provider string
	after    time.Duration
}

func (e *rateLimitError) Error() string {
	return fmt.Sprintf("models: %s rate limited (retry after %s)", e.provider, e.after)
}
func (e *rateLimitError) Is(target error) bool { return target == ErrRateLimited }

// statusError is a non-2xx answer. The response body is never kept: a provider
// may echo the prompt in it.
type statusError struct {
	provider string
	status   int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("models: %s answered status %d", e.provider, e.status)
}

func (e *statusError) Is(target error) bool {
	switch target {
	case ErrProviderUnavailable:
		return e.status >= 500
	case ErrProviderRejected:
		return e.status < 500
	}
	return false
}

func retryable(err error) bool {
	return errors.Is(err, ErrRateLimited) || errors.Is(err, ErrProviderUnavailable)
}

func isNoRoute(err error) bool { return errors.Is(err, ErrNoRoute) }
