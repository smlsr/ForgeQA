---
area: quality
ticket: C-003
trigger: red-ci
severity: low
status: new
seen-before: [quality--W-025--forbidden-tokens-in-test-strings]
date: 2026-10-07
---
# Sample source code inside test fixtures must avoid `fmt.Print`

**Pattern.** A fixture repository held a Go file whose content was `fmt.Println(1)` inside a string constant of a `_test.go` file. `scripts/forbidden.sh` greps `*.go` under `pkg/` and `cmd/` for `fmt.Print` and failed `make forbidden`. Cassettes under `testdata/` are excluded, but the test constant is not.

**Rule.** In fixture code written inside a Go test, use `fmt.Sprint` (or any call outside the forbidden list) for sample programs, then record the cassette again if it captured the text.

**Check.** `make forbidden` before the first push of a test that embeds sample source.
