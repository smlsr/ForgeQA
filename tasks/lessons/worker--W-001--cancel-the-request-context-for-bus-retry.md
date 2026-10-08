---
area: worker
ticket: W-001
trigger: self-review
severity: high
status: new
seen-before: []
date: 2026-10-07
---
# A stopping bus consumer must cancel the delivery's own context

**Pattern.** `bus.Subscriber.Deliver` answers `RETRY` only when the context it was called with is done; a handler error while that context is alive is retried 5 times and then answered `DROP`. My first worker cancelled a context derived inside the handler. The runner stopped correctly, but the subscriber saw a live request context and dropped the event, so the run would never have been redelivered.

**Rule.** A process that consumes the bus makes the HTTP server's `BaseContext` the process context (`http.Server.BaseContext`), so every delivery's context ends with it. Handlers keep running their current unit of work under `context.WithoutCancel` and return `ctx.Err()` at the next boundary.

**Check.** `TestWorker_AC7_GracefulShutdownFinishesTheStageAndReturnsTheDeliveryForRedelivery` posts a delivery over HTTP, stops the server mid-stage and expects the answer `RETRY`.
