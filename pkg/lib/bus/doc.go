// Package bus is the FORGE-QA message bus: CloudEvents 1.0 over the Dapr
// pub/sub component qa-bus.
//
// qa-api, qa-worker and qa-poller talk to each other only through this
// package. types.go holds one constant per event type and the Catalog that
// says who publishes it, who consumes it and which data keys it carries; it is
// kept equal to docs/technical/contracts/BUS_EVENTS.md by a test.
//
// Publisher.Publish builds the envelope (ULID id, source forge-qa/<cmd>, UTC
// time, application/json), refuses a type that is not in the Catalog, refuses
// an event without its required data keys, refuses a data key that names a
// secret (authorization, secret, token, prompt, completion, bytes) and passes
// every remaining value through pkg/util/redact before anything leaves the
// process. DaprPublisher sends it through the sidecar; FakeBus keeps it in
// memory for tests.
//
// Subscriber consumes events. Delivery is at-least-once, so every delivery
// first claims (consumer, event id) in qa_bus_dedupe: a redelivered event is
// acknowledged without running its handler again. A handler error is retried
// in process with backoff up to a fixed number of attempts, then the delivery
// is dropped with an error log and a metric. Topics equal type names
// (programmatic subscriptions), so a handler is registered per type.
package bus
