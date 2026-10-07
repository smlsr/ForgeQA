// Package observe verifies behaviour that is only visible in logs, metrics,
// statistics or traces. After a test action, Verifier.Verify reads each
// assertion's source through an ObservationAdapter (loki, datadog, prometheus,
// stdout, file, otlp-capture, twoway), keeps only the signal that falls between
// the assertion's marks and carries the run marker, polls until the expectation
// holds or the poll window ends, stores an excerpt (at most 200 lines or 100
// samples) as evidence, writes a qa_observations row and returns an
// Observation. Observations map to junit-style TestResults for S10; an
// unmatched observation carries a hint that tells S10 whether the product, the
// test or the environment is at fault.
//
// Assertions are validated before any source is queried. An assertion that
// would put a credential into evidence (an authorization, cookie, password or
// token field) is rejected, and excerpts are redacted again before they are
// stored.
//
// Verifier.Port adapts the package to the ports.Observe interface.
package observe
