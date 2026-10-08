// Package connectors is the framework every connector ticket builds on.
//
// The pipeline sees one tracker and one source-control host per project, whatever
// the vendor: TrackerAdapter and ScmAdapter are the ports.Tracker and ports.Scm
// contracts. The Registry reads a project's enabled qa_connectors rows, checks
// each config against its per-kind JSON schema, resolves the secret reference
// through ports.SecretResolver at call time, and builds the adapters with the
// factories connector packages register. A project without a tracker gets a
// LoggingNoopTracker that records every write it would have made.
//
// HTTPClient is the one HTTP client connectors use: timeouts, retries on 429 and
// 5xx with Retry-After, a rate limit per host, one OTel egress span per call and
// logs that never carry a header. The testutil subpackage records and replays
// HTTP with go-vcr so connector tests never call a live vendor.
package connectors
