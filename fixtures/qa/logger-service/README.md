# logger-service

Q8 fixture: a logger-only ticket must select no browser or SIP skill and pull no such image.

- Stack: Go 1.23 log consumer: stdin to stdout JSON lines plus a heartbeat; no HTTP, no UI, no voice.
- Health: stdout heartbeat line.
- Intentional bug: FIXTURE_BUG=1 drops entries of level error: exactly the test tagged `@ac AC-2` fails.
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `make run` reads stdin and prints a heartbeat every second; `docker compose up -d --wait`.
Test it: `make test` (go test ./...).

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
