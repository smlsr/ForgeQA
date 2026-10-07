#!/usr/bin/env bash
# Entry point of the forge-qa composite action. Inputs arrive as INPUT_* environment
# variables so no input is ever interpolated into a shell command line.
set -euo pipefail

fail() {
  echo "::error title=forge-qa::$1"
  exit 2
}

api_url="${INPUT_API_URL:-}"
api_key="${INPUT_API_KEY:-}"
project="${INPUT_PROJECT:-}"
pr="${INPUT_PR:-}"
cli="${INPUT_CLI:-forge-qa}"

[ -n "$api_url" ] || fail "input api-url is required"
[ -n "$api_key" ] || fail "input api-key is required"
[ -n "$project" ] || fail "input project is required"
[ -n "$pr" ] || fail "input pr is required: run on a pull_request or issue_comment event, or pass pr"

case "$api_url" in
  http://* | https://*) ;;
  *) fail "input api-url must start with http:// or https://" ;;
esac
case "$pr" in
  '' | *[!0-9]*) fail "input pr must be a pull request number, got '$pr'" ;;
esac
command -v "$cli" >/dev/null 2>&1 || fail "forge-qa CLI '$cli' not found on PATH"

echo "::add-mask::$api_key"

code=0
FORGE_QA_API_KEY="$api_key" "$cli" ci --api-url "$api_url" --project "$project" --pr "$pr" || code=$?

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  echo "exit-code=$code" >>"$GITHUB_OUTPUT"
fi
exit "$code"
