# MEMORY

## purpose
HTTP API under test: playwright-api, schemathesis, spectral and oasdiff, pact runs.

## services
- api-service: Node 20 + Hono REST service with `openapi.yaml`. Port 3001.

## build_run
- Build: `make build`. Run: `make run` serves http://localhost:3001; `docker compose up -d --wait`.

## test_commands
- `make test` (node --test); one test: `node --test --test-name-pattern="AC-4" test/*.test.js`.

## environments
- local-compose: `http://localhost:3001`, healthcheck `http://localhost:3001/openapi.json`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never edit files outside the writeScope in qa.yaml.
