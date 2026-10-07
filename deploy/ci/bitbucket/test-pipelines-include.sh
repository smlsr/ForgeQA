#!/usr/bin/env bash
# Checks deploy/ci/bitbucket-pipelines-include.yml: it parses, it runs
# `forge-qa ci --pr $BITBUCKET_PR_ID`, it refuses to run without a pull request id
# or an API key, and it never prints the key.
# Usage: deploy/ci/bitbucket/test-pipelines-include.sh [root]
set -euo pipefail

root="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)}"
file="$root/deploy/ci/bitbucket-pipelines-include.yml"
fail=0
check() { # check <description> <command...>
  local desc="$1"
  shift
  if "$@"; then echo "ok   $desc"; else echo "FAIL $desc"; fail=1; fi
}

[ -f "$file" ] || { echo "FAIL missing $file"; exit 1; }

if python3 -c 'import yaml' 2>/dev/null; then
  check "yaml parses" python3 -c 'import sys, yaml; yaml.safe_load(open(sys.argv[1]))' "$file"
fi

script_lines() {
  awk '
    /^        script:[[:space:]]*$/ { in_script = 1; next }
    in_script && /^          - / { sub(/^          - /, ""); print; next }
    in_script { in_script = 0 }
  ' "$file"
}

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
script_lines >"$work/step.sh"
mkdir "$work/bin"
cat >"$work/bin/forge-qa" <<'STUB'
#!/bin/sh
echo "$@" >>"$FORGE_QA_STUB_LOG"
STUB
chmod +x "$work/bin/forge-qa"

check "the step has three script lines" test "$(wc -l <"$work/step.sh")" -eq 3
check "the step runs forge-qa ci --pr with the pull request id" grep -qxF 'forge-qa ci --pr "$BITBUCKET_PR_ID"' "$work/step.sh"
check "the image comes from a variable" grep -q 'image: \$FORGE_QA_CLI_IMAGE' "$file"
check "the file holds no literal key" bash -c '! grep -Eq "FORGE_QA_API_KEY[[:space:]]*[:=][[:space:]]*[A-Za-z0-9]" "$1"' _ "$file"
check "the key is never echoed" bash -c '! grep -E "echo[^>]*\$\{?FORGE_QA_API_KEY" "$1"' _ "$work/step.sh"

run_step() { # run_step <env assignments...>
  : >"$work/calls.log"
  env -i PATH="$work/bin:/usr/bin:/bin" FORGE_QA_STUB_LOG="$work/calls.log" "$@" bash -e "$work/step.sh" >"$work/out.log" 2>&1
}

run_ok() { run_step BITBUCKET_PR_ID=42 FORGE_QA_API_KEY=placeholder-value && [ "$(cat "$work/calls.log")" = "ci --pr 42" ]; }
check "with a pull request and a key it calls forge-qa ci --pr 42 once" run_ok

run_no_pr() { ! run_step FORGE_QA_API_KEY=placeholder-value && [ ! -s "$work/calls.log" ] && grep -q "pull requests only" "$work/out.log"; }
check "without a pull request id it fails and does not call forge-qa" run_no_pr

run_no_key() { ! run_step BITBUCKET_PR_ID=42 && [ ! -s "$work/calls.log" ] && grep -q "FORGE_QA_API_KEY" "$work/out.log"; }
check "without an API key it fails and does not call forge-qa" run_no_key

run_quiet() { run_step BITBUCKET_PR_ID=7 FORGE_QA_API_KEY=placeholder-value && ! grep -q "placeholder-value" "$work/out.log"; }
check "the key does not reach the output" run_quiet

exit "$fail"
