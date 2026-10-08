#!/usr/bin/env bash
# Shell test of the forge-qa composite action: action.yml shape and run.sh
# behaviour against a stub CLI. Run from anywhere: bash deploy/ci/github-action/test.sh
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
failures=0

ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; failures=$((failures + 1)); }
check() { # check <name> <command...>
  local name="$1"
  shift
  if "$@"; then ok "$name"; else bad "$name"; fi
}

cat >"$tmp/forge-qa" <<'STUB'
#!/usr/bin/env bash
{
  printf 'argv:'
  printf ' %s' "$@"
  printf '\nkey:%s\n' "${FORGE_QA_API_KEY:-}"
} >"$STUB_OUT"
exit "${STUB_EXIT:-0}"
STUB
chmod +x "$tmp/forge-qa"

run() { # run <env assignments...>; prints stdout, sets $rc
  rc=0
  out="$(env -i PATH="$PATH" STUB_OUT="$tmp/out" GITHUB_OUTPUT="$tmp/gh_output" "$@" bash "$here/run.sh" 2>&1)" || rc=$?
}

valid=(INPUT_API_URL=https://qa.example.com INPUT_API_KEY=s3cr3t-key INPUT_PROJECT=HOS INPUT_PR=42 INPUT_CLI="$tmp/forge-qa")

# action.yml: inputs and composite shape
yml="$here/action.yml"
check "action.yml declares api-url, api-key, project, pr as inputs" \
  python3 - "$yml" <<'PY'
import sys, yaml
a = yaml.safe_load(open(sys.argv[1]))
ins = a["inputs"]
assert all(k in ins for k in ("api-url", "api-key", "project", "pr")), ins.keys()
assert all(ins[k]["required"] is True for k in ("api-url", "api-key", "project"))
assert ins["pr"]["required"] is False and "github.event" in ins["pr"]["default"]
PY
check "action.yml is a composite action running run.sh" \
  python3 - "$yml" <<'PY'
import sys, yaml
a = yaml.safe_load(open(sys.argv[1]))
assert a["runs"]["using"] == "composite"
steps = a["runs"]["steps"]
assert steps and all(s["shell"] == "bash" for s in steps)
assert "run.sh" in steps[0]["run"]
PY
check "action.yml passes inputs only through env, never inline in run" \
  python3 - "$yml" <<'PY'
import sys, yaml
a = yaml.safe_load(open(sys.argv[1]))
for s in a["runs"]["steps"]:
    assert "inputs." not in s["run"], s["run"]
    for k in ("INPUT_API_URL", "INPUT_API_KEY", "INPUT_PROJECT", "INPUT_PR"):
        assert k in s["env"], k
PY
check "usage example is valid YAML and uses the action inputs" \
  python3 - "$here/examples/github-action-usage.yml" <<'PY'
import sys, yaml
w = yaml.safe_load(open(sys.argv[1]))
step = [s for s in w["jobs"]["qa"]["steps"] if "forge-qa-action" in s.get("uses", "")][0]
assert set(step["with"]) >= {"api-url", "api-key", "project"}
assert w["jobs"]["qa"]["permissions"]["checks"] == "write"
PY

# run.sh: happy path
run "${valid[@]}"
check "valid inputs exit 0" [ "$rc" -eq 0 ]
check "CLI receives ci --api-url --project --pr" \
  grep -qx 'argv: ci --api-url https://qa.example.com --project HOS --pr 42' "$tmp/out"
check "API key reaches the CLI by environment only" bash -c "grep -qx 'key:s3cr3t-key' '$tmp/out' && ! grep -q 's3cr3t-key' <(grep '^argv:' '$tmp/out')"
check "API key is masked in the log" bash -c "grep -q '::add-mask::s3cr3t-key' <<<'$out'"
check "exit code is written to GITHUB_OUTPUT" grep -qx 'exit-code=0' "$tmp/gh_output"

# run.sh: CLI failure is propagated
run "${valid[@]}" STUB_EXIT=7
check "CLI exit code 7 is propagated" [ "$rc" -eq 7 ]
check "failing exit code is written to GITHUB_OUTPUT" grep -qx 'exit-code=7' "$tmp/gh_output"

# run.sh: input validation
for missing in INPUT_API_URL INPUT_API_KEY INPUT_PROJECT INPUT_PR; do
  args=()
  for kv in "${valid[@]}"; do [ "${kv%%=*}" = "$missing" ] || args+=("$kv"); done
  run "${args[@]}"
  check "missing $missing exits 2 with an error annotation" bash -c "[ $rc -eq 2 ] && grep -q '::error' <<<'$out'"
done
args=("${valid[@]/INPUT_PR=42/INPUT_PR=4x2}")
run "${args[@]}"
check "non-numeric pr is rejected" [ "$rc" -eq 2 ]
args=("${valid[@]/INPUT_API_URL=https:\/\/qa.example.com/INPUT_API_URL=ftp://qa}")
run "${args[@]}"
check "non-http api-url is rejected" [ "$rc" -eq 2 ]
run INPUT_API_URL=https://qa.example.com INPUT_API_KEY=k INPUT_PROJECT=HOS INPUT_PR=1 INPUT_CLI="$tmp/does-not-exist"
check "missing CLI is reported" bash -c "[ $rc -eq 2 ] && grep -q 'not found' <<<'$out'"
run INPUT_API_URL=https://qa.example.com INPUT_API_KEY=k INPUT_PROJECT='HOS; touch '"$tmp"'/pwned' INPUT_PR=1 INPUT_CLI="$tmp/forge-qa"
check "a hostile project value is passed as one argument, never executed" bash -c "[ ! -e '$tmp/pwned' ] && grep -q -- '--project HOS; touch' '$tmp/out'"

echo
if [ "$failures" -ne 0 ]; then
  echo "$failures check(s) failed"
  exit 1
fi
echo "all checks passed"
