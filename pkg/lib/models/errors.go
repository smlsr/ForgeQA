package models

import (
	"errors"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	// ErrInvalidJSON is returned when a schema request still fails validation
	// after the one retry. It is ports.ErrInvalidJSON.
	ErrInvalidJSON = ports.ErrInvalidJSON
	// ErrBudgetExceeded is returned before a call that would pass the run
	// budget. It is ports.ErrBudgetExceeded.
	ErrBudgetExceeded = ports.ErrBudgetExceeded
	// ErrRateLimited is returned when the provider answered 429 on every attempt.
	ErrRateLimited = errors.New("models: provider rate limited")
	// ErrProvider is returned when the provider failed and the call cannot be
	// retried further: a 4xx other than 429, a 5xx on the last attempt, a
	// malformed answer or a transport error.
	ErrProvider = errors.New("models: provider error")
	// ErrNoRoute is returned when no project row, platform row or environment
	// default names a provider for the logical model.
	ErrNoRoute = errors.New("models: no route for logical model")
	// ErrNotConfigured is returned when a route names a provider that has no
	// endpoint (and no vendor default) configured.
	ErrNotConfigured = errors.New("models: provider not configured")
	// ErrUnsupported is returned when a provider cannot do what was asked, for
	// example embeddings on anthropic.
	ErrUnsupported = errors.New("models: operation not supported by provider")
	// ErrNoFixture is returned by the mock provider when no reply is registered.
	ErrNoFixture = errors.New("models: mock has no fixture for this prompt")
)

// StatusError is a provider answer with a non-2xx status. It carries no body:
// a vendor error body can echo the prompt, and prompts are never logged.
type StatusError struct {
	// Provider is the provider name.
	Provider string
	// Status is the HTTP status code.
	Status int
	// RetryAfter is the delay the provider asked for, 0 when none.
	RetryAfter time.Duration
}

// Error implements error.
func (e *StatusError) Error() string {
	return fmt.Sprintf("models: %s answered http %d", e.Provider, e.Status)
}
