// Package testutil is the recorded-HTTP harness every connector ticket uses.
//
// New opens a go-vcr cassette under testdata/ and returns a round tripper to hand
// to connectors.HTTPOptions.Transport. By default it only replays: a request the
// cassette does not hold fails the test and never reaches the network. Setting
// QA_VCR_RECORD=1 records against the real vendor instead. Both directions pass
// through the same scrubber, so a cassette on disk holds no credential, no
// cookie, no token in a URL and no registered secret, and a replayed request
// matches the scrubbed cassette.
package testutil
