#!/usr/bin/env bash
# Checks deploy/ci/bitbucket/bitbucket-pipelines-include.yml: the pull request
# step runs `forge-qa ci --pr $BITBUCKET_PR_ID`, takes the API key from a
# repository variable and carries no credential. Usage: test-include.sh [file]
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
file="${1:-$here/bitbucket-pipelines-include.yml}"
failures=0

fail() { printf 'FAIL: %s\n' "$1" >&2; failures=$((failures + 1)); }
need() { grep -qE -- "$2" "$file" || fail "$1"; }

[ -f "$file" ] || { printf 'FAIL: %s does not exist\n' "$file" >&2; exit 1; }

need "the step must run: forge-qa ci --pr \$BITBUCKET_PR_ID" '^[[:space:]]+- forge-qa ci --pr \$BITBUCKET_PR_ID$'
need "the step must read the API key from FORGE_QA_API_KEY" 'FORGE_QA_API_KEY'
need "the step must be wired to pull-requests" '^[[:space:]]*pull-requests:'
need "the step must be an anchor the pipeline reuses" '&forge-qa'
need "the pipeline must reuse the step" '- step: \*forge-qa'

if grep -nE '(FORGE_QA_API_KEY|API_KEY|TOKEN|SECRET|PASSWORD)[[:space:]]*[:=][[:space:]]*["'"'"']?[A-Za-z0-9_./+-]{8,}' "$file" >&2; then
  fail "the include must not carry a credential value"
fi

if command -v yq >/dev/null 2>&1; then
  if [ "$(yq -r '.pipelines["pull-requests"]["**"][0].step.script[-1]' "$file" 2>/dev/null || true)" != 'forge-qa ci --pr $BITBUCKET_PR_ID' ]; then
    fail "yq: the last script line of the pull-requests step must be forge-qa ci --pr \$BITBUCKET_PR_ID"
  fi
  if [ "$(yq -r '.pipelines["pull-requests"]["**"][0].step.name' "$file" 2>/dev/null || true)" != 'FORGE-QA' ]; then
    fail "yq: the step must be named FORGE-QA"
  fi
fi

if [ "$failures" -ne 0 ]; then
  printf '%d check(s) failed\n' "$failures" >&2
  exit 1
fi
printf 'bitbucket-pipelines-include.yml: ok\n'
