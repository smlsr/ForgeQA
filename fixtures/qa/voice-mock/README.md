# voice-mock

twoway-voice-e2e end to end without SIP: reads a WAV and a template, writes TRANSCRIPT, STATS, QA and SCORE artifacts into the `disk` bucket, prints the call ids, exits by template evaluation.

- Stack: Go 1.23 fake of the ADDI `twoway` binary (same flags), writes the four artifacts without SIP.
- Health: `voice-mock --version`.
- Intentional bug: FIXTURE_BUG=1 makes the SCORE csat score 9, outside its 1..5 Range: the template run exits 1.
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `bin/voice-mock -dest sip:12345@127.0.0.1:5060 -wav in.wav -bucket disk -out out/output_t -template testdata/pass.json`.
Test it: `make test` (go test ./...); `make selftest-pass` and `make selftest-bug` run the binary.

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
