# MEMORY

## purpose
Backend service under test: gotest-unit, redis-inject, db-seed-and-query, observability and k6 runs.

## services
- go-service: Go 1.23, chi router, Redis stream consumer (go-redis), Postgres table (pgx). Port 8085.

## build_run
- Build: `make build`. Run: `docker compose up -d --wait` starts redis, postgres and the service; `make run` needs REDIS_ADDR and DATABASE_URL.

## test_commands
- `make test` (go test ./...); one test: `go test -run AC2 ./...`.

## environments
- local-compose: `http://localhost:8085`, healthcheck `http://localhost:8085/healthz`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never edit files outside the writeScope in qa.yaml.
