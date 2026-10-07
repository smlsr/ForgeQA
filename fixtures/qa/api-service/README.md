# api-service

HTTP API under test: playwright-api, schemathesis, spectral and oasdiff, pact runs.

- Stack: Node 20 + Hono REST service with `openapi.yaml`.
- Health: http://localhost:3001/openapi.json.
- Intentional bug: FIXTURE_BUG=1 renames the Order field `total` to `amount` in responses and in the served OpenAPI document (a breaking change).
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `make run` serves http://localhost:3001; `docker compose up -d --wait`.
Test it: `make test` (node --test); one test: `node --test --test-name-pattern="AC-4" test/*.test.js`.

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
