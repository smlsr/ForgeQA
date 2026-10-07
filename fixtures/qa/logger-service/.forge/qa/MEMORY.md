# MEMORY

## purpose
Q8 fixture: a logger-only ticket must select no browser or SIP skill and pull no such image.

## services
- logger-service: Go 1.23 log consumer: stdin to stdout JSON lines plus a heartbeat; no HTTP, no UI, no voice.

## build_run
- Build: `make build`. Run: `make run` reads stdin and prints a heartbeat every second; `docker compose up -d --wait`.

## test_commands
- `make test` (go test ./...).

## environments
- local-compose: healthcheck `docker compose logs logger-service`.

## known_flakes
- The flaky test fails its first attempt when `FIXTURE_FLAKY=1` and passes the retry.

## do_not
- Never select playwright-ui or twoway-voice-e2e: this service has no UI and no voice paths.
