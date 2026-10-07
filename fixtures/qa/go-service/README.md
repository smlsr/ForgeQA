# go-service

Backend service under test: gotest-unit, redis-inject, db-seed-and-query, observability and k6 runs.

- Stack: Go 1.23, chi router, Redis stream consumer (go-redis), Postgres table (pgx).
- Health: http://localhost:8085/healthz.
- Intentional bug: FIXTURE_BUG=1 drops the 8% tax from every order total: exactly the test tagged `@ac AC-2` fails.
- Flaky test: set `FIXTURE_FLAKY=1` and the flaky test fails its first attempt and passes the retry (marker file in the temp directory).
- Bug branch: `bug/*` branches of this fixture are simulated by `FIXTURE_BUG=1`, so one checkout covers the PASS and FAIL paths.

Run it: `docker compose up -d --wait` starts redis, postgres and the service; `make run` needs REDIS_ADDR and DATABASE_URL.
Test it: `make test` (go test ./...); one test: `go test -run AC2 ./...`.

`make selftest-pass` runs the tests without the bug and must succeed; `make selftest-bug` runs them with `FIXTURE_BUG=1` and must fail.
Project configuration for FORGE-QA lives in `.forge/qa/`. Everything here is synthetic; there are no secrets.
