---
ticket: W-017
status: coding
branch: warp/W-017-FQA-299
---
# W-017 S08 authoring worker: harness adapter, skill injection, RESULT.json, commit, PR

## Goal
`pkg/lib/harness` (adapters opencode-local, cursor-cli, claude-code-cli, forge, fake; task assembly; RESULT.json parsing)
and `pkg/lib/stages/s08author` (the S08 stage: harness run, subset run, integrity, library candidates, commit on
`qa/{ticketRef}/pass{N}`, push, PR, `AuthoringResult`, revert on violation, test_fix scope).

## AC to test
| AC | Test |
|---|---|
| AC-1 | `TestS08_AC1_fakeHarnessAddsRedisTestAndOpensPR` |
| AC-2 | `TestS08_AC2_policyDeniesSourceWriteAndRunFailsWithWriteScopeViolation`, `TestS08_AC2_postHocDiffCatchesSourceWriteWithoutPolicy` |
| AC-3 | `TestS08_AC3_missingResultJSONFailsNoResultAndLedgersCost` |
| AC-4 | `TestS08_AC4_testFixScopeFailsAndRevertsExtraFileAsRisk` |
| AC-5 | `TestHarness_AC5_playwrightSkillMountsMCPAndItsSkillMD` |
| AC-6 | `go test ./pkg/lib/harness/... ./pkg/lib/stages/s08author/...` |

## Files (all inside the lock)
- `pkg/lib/harness/` interface alias, task assembly, MCP catalog, CLI adapters, forge adapter, fake, RESULT.json reader
- `pkg/lib/stages/s08author/` worker, stage adapter, subset commands, checkout apply/revert, library registration
- `images/qa-worker/harness/` per-harness config templates and the entrypoint contract
- `docs/technical/worker/s08-authoring-worker.md`

## Steps
- [x] read ticket, specs, ports, W-001 pipeline, W-018 integrity, sandbox, fakes
- [ ] harness: types, RESULT.json reader, task assembly, MCP catalog
- [ ] harness: CLI adapters (opencode-local, cursor-cli, claude-code-cli), forge, fake
- [ ] s08author: worker (sandbox, harness, subset, integrity, revert, commit, push, PR, library)
- [ ] s08author: pipeline stage adapter
- [ ] tests per AC (fake sandbox + host sandbox + real git)
- [ ] docs page, image config templates
- [ ] gates: gofmt, vet, lint, forbidden, docs-check, gitleaks, RESULT.json

## Decisions
See RESULT.json `assumptions`.

## Blockers
- C-006 (git lib) is not on main: the worker consumes `ports.Git` and tests use a git-CLI implementation of it.
- `cmd/qa-modelproxy` is outside the lock: adapters only receive the proxy URL and never a provider key.

## Verification
(filled in at the end)

## Review
(filled in at the end)
