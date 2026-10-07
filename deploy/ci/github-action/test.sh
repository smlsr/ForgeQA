#!/usr/bin/env bash
# Shell test of the forge-qa composite action: the declared inputs, the way they
# reach the CLI, outputs and exit codes. No network: a stub `forge-qa` stands in
# for the real CLI. Run from anywhere: bash deploy/ci/github-action/test.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
action="$here/action.yml"
runner="$here/run.sh"
example="$here/example-workflow.yml"

pass=0 failed=0
ok()   { pass=$((pass + 1)); printf 'ok   %s\n' "$1"; }
bad()  { failed=$((failed + 1)); printf 'FAIL %s\n' "$1"; }
check() { # check <name> <command...>
  local name="$1"; shift
  if "$@" >/dev/null 2>&1; then ok "$name"; else bad "$name"; fi
}
has()  { grep -Eq -- "$1" "$2"; }
lacks(){ ! grep -Eq -- "$1" "$2"; }

# inputs(file) prints the names declared under the top-level `inputs:` block.
inputs() { awk '/^inputs:/{f=1;next} /^[a-z]/{f=0} f && /^  [a-z][a-z-]*:/{gsub(/[ :]/,"");print}' "$1"; }
# input_block(name) prints the lines of one input declaration.
input_block() { awk -v n="$1" '/^inputs:/{f=1;next} /^[a-z]/{f=0} f && $0 ~ "^  "n":"{p=1;next} f && /^  [a-z]/{p=0} f&&p' "$action"; }


# --- AC-5: composite action inputs ------------------------------------------
check "action is composite" has '^  using: composite$' "$action"
for name in api-url api-key project pr ticket timeout artifacts risk-exit cli; do
  check "input $name is declared" grep -qx "$name" <(inputs "$action")
  check "input $name has a description" grep -q 'description:' <(input_block "$name")
done
for name in api-url api-key project; do
  check "input $name is required" grep -q 'required: true' <(input_block "$name")
done
for name in pr ticket timeout artifacts risk-exit cli; do
  check "input $name is optional with a default" bash -c "grep -q 'required: false' <<<\"\$1\" && grep -q 'default:' <<<\"\$1\"" _ "$(input_block "$name")"
done
check "pr defaults to the triggering pull request" has 'default: \$\{\{ github.event.pull_request.number \|\| github.event.issue.number \}\}' "$action"
check "outputs overall, run-url, exit-code" bash -c "grep -q '^  overall:' '$action' && grep -q '^  run-url:' '$action' && grep -q '^  exit-code:' '$action'"
check "every input reaches the step as an INPUT_ variable" bash -c "
  for pair in api-url:INPUT_API_URL project:INPUT_PROJECT pr:INPUT_PR ticket:INPUT_TICKET timeout:INPUT_TIMEOUT artifacts:INPUT_ARTIFACTS risk-exit:INPUT_RISK_EXIT cli:INPUT_CLI; do
    grep -q \"\${pair#*:}: \\\${{ inputs.\${pair%%:*} }}\" '$action' || exit 1
  done"
check "api-key reaches the CLI through FORGE_QA_API_KEY" has 'FORGE_QA_API_KEY: \$\{\{ inputs.api-key \}\}' "$action"
check "api-key is referenced exactly once" test "$(grep -c 'inputs.api-key' "$action")" -eq 1
check "no input is interpolated into a run: line" bash -c "! grep -E '^\s+run:.*inputs\.' '$action'"
check "the run step calls run.sh from the action path" has 'run: \$\{\{ github.action_path \}\}/run.sh' "$action"
check "run.sh is executable" test -x "$runner"
check "run.sh parses" bash -n "$runner"

# --- the example workflow only uses declared inputs --------------------------
check "example uses the action" has 'uses: ttec/forge-qa-action@v1' "$example"
used="$(awk '/uses: ttec\/forge-qa-action/{f=1;next} f&&/^      - /{f=0} f&&/^          [a-z-]+:/{sub(/^ +/,"");sub(/:.*/,"");print}' "$example")"
missing=""
for u in $used; do
  grep -qx "$u" <(inputs "$action") || missing="$missing $u"
done
if [ -z "$missing" ] && [ -n "$used" ]; then ok "example passes only declared inputs ($(echo $used))"; else bad "example passes undeclared inputs:$missing"; fi
for req in api-url api-key project; do
  check "example sets required input $req" grep -qx "$req" <<<"$used"
done

# --- run.sh behaviour against a stub CLI ------------------------------------
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
stub="$work/forge-qa"
cat >"$stub" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$STUB_DIR/argv"
printf '%s' "${FORGE_QA_API_KEY:-}" >"$STUB_DIR/key"
if [ -n "${STUB_OVERALL:-}" ]; then
  printf '{"overall":"%s","runUrl":"https://qa.example.com/qa/runs/R1"}\n' "$STUB_OVERALL" >forge-qa-verdict.json
fi
exit "${STUB_EXIT:-0}"
STUB
chmod +x "$stub"

KEY="fixture-api-key-for-the-action-test"

run() { # run <case> [VAR=value ...]; leaves stdout in $work/out, outputs in $work/gh-output
  local name="$1"; shift
  local dir="$work/$name"
  mkdir -p "$dir"
  : >"$dir/gh-output"
  set +e
  ( cd "$dir" && env -i PATH="$PATH" HOME="$work" STUB_DIR="$dir" GITHUB_OUTPUT="$dir/gh-output" \
      INPUT_API_URL="https://qa.example.com" INPUT_PROJECT="shop" INPUT_PR="42" INPUT_TIMEOUT="60m" \
      INPUT_ARTIFACTS="false" INPUT_RISK_EXIT="3" INPUT_CLI="$stub" FORGE_QA_API_KEY="$KEY" "$@" \
      bash "$runner" >"$dir/out" 2>"$dir/err" )
  echo $? >"$dir/code"
  set -e
}
code() { cat "$work/$1/code"; }
argv() { tr '\n' ' ' <"$work/$1/argv"; }

run pass STUB_OVERALL=pass STUB_EXIT=0
check "pass: exit 0" test "$(code pass)" = 0
check "pass: arguments" test "$(argv pass)" = "ci --api-url https://qa.example.com --project shop --pr 42 --timeout 60m --risk-exit 3 "
check "pass: api key reaches the CLI by environment" test "$(cat "$work/pass/key")" = "$KEY"
check "pass: api key is not on the command line" lacks "$KEY" "$work/pass/argv"
check "pass: api key is masked in the log" grep -q "::add-mask::$KEY" "$work/pass/out"
check "pass: output overall" grep -qx 'overall=pass' "$work/pass/gh-output"
check "pass: output run-url" grep -qx 'run-url=https://qa.example.com/qa/runs/R1' "$work/pass/gh-output"
check "pass: output exit-code" grep -qx 'exit-code=0' "$work/pass/gh-output"

run fail STUB_OVERALL=fail STUB_EXIT=2
check "fail: the CLI's exit code 2 is the step's exit code" test "$(code fail)" = 2
check "fail: output overall" grep -qx 'overall=fail' "$work/fail/gh-output"

run risk STUB_OVERALL=risk STUB_EXIT=3 INPUT_RISK_EXIT=0
check "risk: risk-exit is forwarded to the CLI" bash -c "grep -qx -- '--risk-exit' '$work/risk/argv' && grep -qx '0' '$work/risk/argv'"
check "risk: output overall" grep -qx 'overall=risk' "$work/risk/gh-output"

run opts STUB_OVERALL=pass INPUT_TICKET=FQA-12 INPUT_ARTIFACTS=true INPUT_TIMEOUT=90s
check "options: ticket is forwarded" bash -c "grep -qx -- '--ticket' '$work/opts/argv' && grep -qx 'FQA-12' '$work/opts/argv'"
check "options: artifacts adds --artifacts" grep -qx -- '--artifacts' "$work/opts/argv"
check "options: timeout is forwarded" grep -qx '90s' "$work/opts/argv"

run noticket STUB_OVERALL=pass
check "no ticket: --ticket is left to the CLI" lacks -- '--ticket' "$work/noticket/argv"
check "no artifacts: --artifacts is absent" lacks -- '--artifacts' "$work/noticket/argv"

run nover STUB_EXIT=0
check "no verdict file: overall output is empty, step still succeeds" bash -c "test \"\$(cat '$work/nover/code')\" = 0 && grep -qx 'overall=' '$work/nover/gh-output'"

run nokey FORGE_QA_API_KEY=
check "empty api key: refused with 64 before the CLI runs" bash -c "test \"\$(cat '$work/nokey/code')\" = 64 && test ! -e '$work/nokey/argv'"
run badpr INPUT_PR=abc
check "non-numeric pr: refused with 64" test "$(code badpr)" = 64
run nopr INPUT_PR=
check "empty pr (event without a pull request): refused with a message" bash -c "test \"\$(cat '$work/nopr/code')\" = 64 && grep -q 'set the pr input' '$work/nopr/err'"
run badurl INPUT_API_URL="javascript:alert(1)"
check "api-url that is not http(s): refused" test "$(code badurl)" = 64
run badticket INPUT_TICKET='FQA-1; rm -rf /'
check "ticket with shell syntax: refused" test "$(code badticket)" = 64
run badtimeout INPUT_TIMEOUT=forever
check "timeout in a wrong format: refused" test "$(code badtimeout)" = 64
run badproject INPUT_PROJECT='a b'
check "project with a space: refused" test "$(code badproject)" = 64
run badart INPUT_ARTIFACTS=maybe
check "artifacts other than true/false: refused" test "$(code badart)" = 64
run badrisk INPUT_RISK_EXIT=-1
check "risk-exit that is not a number: refused" test "$(code badrisk)" = 64

printf '\n%d passed, %d failed\n' "$pass" "$failed"
[ "$failed" -eq 0 ]
