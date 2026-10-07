#!/usr/bin/env bash
# Boots, checks, tests and stops the six systems under test of fixtures/qa.
#
#   fixtures/qa/fixtures.sh up       docker compose up -d --build --wait for the five compose fixtures,
#                                    build voice-mock, then run the healthchecks
#   fixtures/qa/fixtures.sh health   poll every healthcheck (default 90 s, HEALTH_TIMEOUT)
#   fixtures/qa/fixtures.sh down     docker compose down for the five compose fixtures
#   fixtures/qa/fixtures.sh test     make test in every fixture directory
#
# Healthchecks: web-app :5173, api-service :3001/openapi.json, go-service :8085/healthz,
# python-service :8000/docs, logger-service stdout heartbeat, voice-mock --version.
# Exit codes: 0 ok, 1 a fixture failed, 2 usage.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
compose_fixtures=(web-app api-service go-service logger-service python-service)
all_fixtures=("${compose_fixtures[@]}" voice-mock)
timeout="${HEALTH_TIMEOUT:-90}"

compose() { # compose <fixture> <args...>
  local f="$1"
  shift
  docker compose -f "$here/$f/docker-compose.yml" "$@"
}

up() {
  local pids=() f
  for f in "${compose_fixtures[@]}"; do
    compose "$f" up -d --build --wait --wait-timeout "$timeout" >"/tmp/qa-fixture-$f.up.log" 2>&1 &
    pids+=($!)
  done
  (cd "$here/voice-mock" && go build -o bin/voice-mock .)
  local failed=0 i=0
  for pid in "${pids[@]}"; do
    if ! wait "$pid"; then
      echo "up: ${compose_fixtures[$i]} failed, see /tmp/qa-fixture-${compose_fixtures[$i]}.up.log" >&2
      failed=1
    fi
    i=$((i + 1))
  done
  [ "$failed" = 0 ] || exit 1
  health
}

check() { # check <fixture>
  case "$1" in
    web-app) curl -fsS -o /dev/null http://localhost:5173/ ;;
    api-service) curl -fsS http://localhost:3001/openapi.json | grep -q '"openapi"' ;;
    go-service) curl -fsS http://localhost:8085/healthz | grep -q '"ok"' ;;
    python-service) curl -fsS -o /dev/null http://localhost:8000/docs ;;
    logger-service) compose logger-service logs --no-log-prefix logger-service 2>/dev/null | grep -q '"msg":"heartbeat"' ;;
    voice-mock) "$here/voice-mock/bin/voice-mock" --version | grep -q '^voice-mock ' ;;
  esac
}

health() {
  local deadline=$((SECONDS + timeout)) f failed=0
  for f in "${all_fixtures[@]}"; do
    until check "$f" 2>/dev/null; do
      if [ "$SECONDS" -ge "$deadline" ]; then
        echo "health: $f did not respond within ${timeout}s" >&2
        failed=1
        break
      fi
      sleep 1
    done
    [ "$failed" = 1 ] || echo "health: $f ok"
    failed=0
  done
}

down() {
  local f
  for f in "${compose_fixtures[@]}"; do
    compose "$f" down --volumes --remove-orphans
  done
}

run_tests() {
  local f
  for f in "${all_fixtures[@]}"; do
    echo "== $f"
    make -C "$here/$f" test
  done
}

case "${1:-}" in
  up) up ;;
  health) health ;;
  down) down ;;
  test) run_tests ;;
  *)
    sed -n '2,13p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' >&2
    exit 2
    ;;
esac
