#!/usr/bin/env bash
# Fails when a forbidden library or call appears in Go sources.
# Usage: scripts/forbidden.sh [root]   (root defaults to the repo root)
# Prints "<file>:<line>: forbidden token <token> (<reason>)" per hit, exits 1 on any hit.
set -euo pipefail

root="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
cd "$root"

# token|extended regex|reason|scope  (scope: all = every Go file, cmdpkg = cmd/ and pkg/ only)
rules=(
  'gin-gonic|gin-gonic|Chi is the only router|all'
  'labstack/echo|labstack/echo|Chi is the only router|all'
  'gofiber|gofiber|Chi is the only router|all'
  'gorilla/mux|gorilla/mux|Chi is the only router|all'
  'dd-trace-go|dd-trace-go|telemetry is OpenTelemetry only|all'
  'AutoMigrate|AutoMigrate|schema comes from db/migrations only|all'
  'fmt.Print|fmt\.Print|use pkg/util/log, never stdout prints|cmdpkg'
  'nats.Connect|nats\.Connect|the bus is Dapr qa-bus only|all'
  'redis.NewClient|redis\.NewClient|only pkg/lib/bus may open a redis client|all'
)

# Paths that never count: the spec pack, vendored or generated trees, fixtures
# for this script's own tests, and non-Go documentation.
excludes=(
  --exclude-dir=FORGEQA
  --exclude-dir=node_modules
  --exclude-dir=vendor
  --exclude-dir=testdata
  --exclude-dir=.git
  --exclude-dir=bin
  --exclude-dir=.turbo
)

status=0
for rule in "${rules[@]}"; do
  IFS='|' read -r token pattern reason scope <<<"$rule"
  case "$scope" in
    cmdpkg) targets=()
            for d in cmd pkg; do [ -d "$d" ] && targets+=("$d"); done ;;
    *)      targets=(.) ;;
  esac
  [ "${#targets[@]}" -gt 0 ] || continue

  hits=$(grep -rnE --include='*.go' --include='go.mod' "${excludes[@]}" -e "$pattern" "${targets[@]}" 2>/dev/null || true)
  # A transitive dependency (go.mod "// indirect") is not an import of the forbidden library.
  hits=$(printf '%s\n' "$hits" | grep -vE '(^|/)go\.mod:[0-9]+:.*// indirect' || true)
  if [ "$token" = "redis.NewClient" ] && [ -n "$hits" ]; then
    hits=$(printf '%s\n' "$hits" | grep -vE '^(\./)?pkg/lib/bus/' || true)
  fi
  if [ -n "$hits" ]; then
    while IFS= read -r hit; do
      file_line="${hit%%:*}:$(printf '%s' "${hit#*:}" | cut -d: -f1)"
      printf '%s: forbidden token %s (%s)\n' "${file_line#./}" "$token" "$reason"
    done <<<"$hits"
    status=1
  fi
done

if [ "$status" -ne 0 ]; then
  echo "forbidden: failed" >&2
fi
exit "$status"
