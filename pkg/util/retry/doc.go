// Package retry runs an operation again after transient failures, with
// exponential backoff, jitter and respect for a server's Retry-After.
//
// Do calls the function up to Config.MaxAttempts times. Between attempts it
// sleeps BaseDelay * Multiplier^(n-1), reduced by jitter and never above
// MaxDelay. Config.RetryIf decides which errors are worth another try. An
// error wrapped with AfterError (for example from an HTTP 429 or 503 carrying
// a Retry-After header, see ParseRetryAfter) raises that wait to at least the
// requested delay. Sleeping goes through a clock.Clock so tests use
// clock.Fake and finish instantly.
package retry
