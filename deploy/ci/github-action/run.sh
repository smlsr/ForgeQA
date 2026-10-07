#!/usr/bin/env bash
# Entry point of the forge-qa composite action. Reads the action inputs from
# INPUT_* variables and the API key from FORGE_QA_API_KEY, runs `forge-qa ci`,
# publishes outputs to $GITHUB_OUTPUT and exits with the CLI's exit code.
set -euo pipefail

fail() { printf '::error title=forge-qa::%s\n' "$1" >&2; exit 64; }

[ -n "${FORGE_QA_API_KEY:-}" ] || fail "api-key is empty"
printf '::add-mask::%s\n' "$FORGE_QA_API_KEY"

api_url="${INPUT_API_URL:-}"
project="${INPUT_PROJECT:-}"
pr="${INPUT_PR:-}"
ticket="${INPUT_TICKET:-}"
timeout="${INPUT_TIMEOUT:-60m}"
artifacts="${INPUT_ARTIFACTS:-false}"
risk_exit="${INPUT_RISK_EXIT:-3}"
cli="${INPUT_CLI:-forge-qa}"

[[ "$api_url" =~ ^https?://[^[:space:]]+$ ]] || fail "api-url must be an http(s) URL"
[[ "$project" =~ ^[A-Za-z0-9._-]+$ ]] || fail "project is empty or has characters outside [A-Za-z0-9._-]"
[[ "$pr" =~ ^[0-9]+$ ]] || fail "pr must be a pull request number; this workflow event has none, set the pr input"
[[ -z "$ticket" || "$ticket" =~ ^[A-Z][A-Z0-9]+-[0-9]+$ ]] || fail "ticket must look like FQA-12"
[[ "$timeout" =~ ^[0-9]+[smh]$ ]] || fail "timeout must look like 90s, 60m or 2h"
[[ "$risk_exit" =~ ^[0-9]+$ ]] || fail "risk-exit must be a number"
case "$artifacts" in true|false) ;; *) fail "artifacts must be true or false" ;; esac

args=(ci --api-url "$api_url" --project "$project" --pr "$pr" --timeout "$timeout" --risk-exit "$risk_exit")
[ -z "$ticket" ] || args+=(--ticket "$ticket")
[ "$artifacts" != "true" ] || args+=(--artifacts)

verdict="forge-qa-verdict.json"
rm -f "$verdict"

code=0
"$cli" "${args[@]}" || code=$?

json_field() { # json_field <key>
  if command -v jq >/dev/null 2>&1; then
    jq -r --arg k "$1" '.[$k] // empty' "$verdict" 2>/dev/null || true
  else
    sed -n 's/.*"'"$1"'"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$verdict" | head -n 1
  fi
}

overall="" run_url=""
if [ -f "$verdict" ]; then
  overall="$(json_field overall)"
  run_url="$(json_field runUrl)"
fi

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  {
    printf 'overall=%s\n' "$overall"
    printf 'run-url=%s\n' "$run_url"
    printf 'exit-code=%s\n' "$code"
  } >>"$GITHUB_OUTPUT"
fi

exit "$code"
