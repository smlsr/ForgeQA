// Package fakes holds one in-memory fake per port in pkg/lib/ports. Fakes are
// deterministic (ids, clocks and hashes derive from counters and inputs), safe
// for concurrent use, record every call, and let a test script replies
// (OnGetIssue, Reply, OnExec) or failures (FailWith). Each fake passes its own
// conformance suite from pkg/lib/ports/portstest, so a fake is the reference
// behaviour an implementation has to match.
//
// Recorded calls hold method names and short identifiers (keys, markers, hashes,
// lengths); they never hold secret values, prompt or completion text, or
// artifact bytes.
package fakes
