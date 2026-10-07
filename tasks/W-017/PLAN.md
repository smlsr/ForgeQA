---
ticket: W-017
status: review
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
- [x] harness: types, RESULT.json reader, task assembly, MCP catalog
- [x] harness: CLI adapters (opencode-local, cursor-cli, claude-code-cli), forge, fake
- [x] s08author: worker (sandbox, harness, subset, integrity, revert, commit, push, PR, library)
- [x] s08author: pipeline stage adapter
- [x] tests per AC (fake sandbox + host sandbox + real git)
- [x] docs page, image config templates
- [x] gates: gofmt, vet, lint, forbidden, docs-check, gitleaks, RESULT.json

## Decisions
See RESULT.json `assumptions`.

## Blockers
- C-006 (git lib) is not on main: the worker consumes `ports.Git` and tests use a git-CLI implementation of it.
- `cmd/qa-modelproxy` is outside the lock: adapters only receive the proxy URL and never a provider key.

## Verification
- `go test -race -cover ./pkg/lib/harness/... ./pkg/lib/stages/s08author/...`: ok, 90.4% and 88.5% of statements; `-count=3` stable
- AC-1 to AC-4 run over a real bare git remote built from `fixtures/qa/go-service`, the host sandbox (real policy, real `go test ./tests/redis/...`) and the real `integrity.Check`; only the harness, SCM, library, ledger and bundle are fakes
- `go test` over every package outside `FORGEQA/`: ok
- `make fmt-check vet forbidden lint`: ok; `go run ./cmd/docs-check`: ok
- gitleaks on `origin/main..HEAD` and on the new folders: no leaks (the 49 findings in full history predate this branch)

## Review
Self-review as a staff engineer:
- Inside the lock: `pkg/lib/harness`, `pkg/lib/stages/s08author`, `images/qa-worker/harness`, `tasks/W-017`, the technical page, plus one new lesson file.
- A violation is decided on a checkout the worker owns, with the diff recomputed from git, so a hidden write cannot ride the sandbox's own report. Unsafe paths (`..`, `.git`, symlink components) are violations before anything is written.
- Cost is ledgered before any outcome is mapped, so a failed run still shows its spend.
- No provider key reaches an agent: adapters take the proxy URL, refuse credential-like env names, and keep the placeholder in config files because the sandbox refuses key-like env names (lesson written).
- Prompt and completion bodies are never logged; stderr is cut to 400 characters.
- Known limits are in RESULT.json assumptions and blockers: no force push for a rerun of the same pass, `cursor-agent` proxy setup, C-006 and F-001 not on main.
