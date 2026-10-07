// Package driver places one twoway call and brings the result back.
//
// The Catalog is the voice route catalog (qa_voice_routes, seeded from the
// routes of voice.yaml). Select picks the cheapest route enabled in an
// environment that offers the features and languages a case needs, or returns
// a NoRouteError that renders the route request for the ADDI team.
//
// Driver.Run takes a sandbox session and a RunSpec. It checks the cost gate,
// copies the WAV and the compiled template into the session, leases a free
// -listen port, runs
//
//	gotestsum --junitfile <dir>/e2e-report-<name>.xml --ignore-non-json-output-lines --raw-command -- \
//	  <bin> -gotest -listen <bind>:<port> -out <dir>/output_<name>_<id> -dest <route> -wav <wav> -bucket <bucket> -template <name>.json
//
// waits for it, parses the call ids and the JUnit file, downloads one object
// per required source of the artifact registry from the bucket and stores
// everything as evidence. A missing artifact, a call that never connected or a
// JUnit file that never appeared is reported in Result, with the environment
// classification hint, and is not an error.
//
// The package is the one place that knows the twoway command line. The
// scenario, the WAV and the template come from the other voice packages; the
// session, evidence, approvals and object store come in through pkg/lib/ports.
package driver
