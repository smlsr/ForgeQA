---
ticket: P-017
prompt: Implement P-017
branch: warp/P-017-FQA-247
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:20
---
# P-017 — Sandbox adapter: interface, docker impl, host dev mode, egress and write scope

## Goal
`pkg/lib/sandbox` implements `ports.Sandbox` for docker (internal network, egress proxy sidecar, non-root, read-only rootfs, limits) and for host dev mode, with policy checks on every exec/write/delete, rename-aware `Diff`, artifact collection, wall-time ledgering and a `Fake`; `cmd/qa-egress` is the allow-list CONNECT proxy.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestSandbox_AC1_dockerStartExecClose` (integration, docker) | `go test -tags integration ./pkg/lib/sandbox/... ./cmd/qa-egress/...` | todo |
| AC-2 | `TestSandbox_AC2_writeOutsideScopeDenied` (integration), `TestHost_AC2_writeOutsideScopeDenied` | same | todo |
| AC-3 | `TestSandbox_AC3_egressAllowListOnly` (integration), `TestEgress_AC3_deniesUnlistedHostAndLogsIt`, `TestEgress_AC3_connectAllowedHostTunnels` | same | todo |
| AC-4 | `TestSandbox_AC4_timeoutKillsAndRemoves` (integration), `TestHost_AC4_timeoutKillsCommand` | same | todo |
| AC-5 | `TestSandbox_AC5_renameReportsBothPaths` (integration), `TestHost_AC5_renameReportsBothPaths` | same | todo |
| AC-6 | whole `integration` run + `TestSandbox_AC6_hostModeRefusedInProd`, `TestFake_AC6_*` | same | todo |

## Files (all inside my lock units)
- `pkg/lib/sandbox/` — Options, Spec validation, ScopePolicy, shared session (policy gate, post-exec scope check and revert, git-based Diff, Collect, ledger), host and docker backends, minimal Docker Engine API client, Fake.
- `cmd/qa-egress/` — allow-list HTTP CONNECT/forward proxy.
- `images/qa-egress/Dockerfile` — distroless image of the proxy.
- `docs/technical/platform/sandbox-adapter.md`.
- `tasks/P-017/`.

## Steps
- [x] 1. Plan.
- [ ] 2. `cmd/qa-egress` proxy + unit tests (AC-3 proxy half).
- [ ] 3. Shared session core, ScopePolicy, host backend, Fake + unit tests (AC-2/4/5/6 host half).
- [ ] 4. Docker Engine client and docker backend; integration tests (AC-1..AC-6).
- [ ] 5. Wire one line in `cmd/qa-worker/wire.go`? (see Decisions).
- [ ] Docs: `docs/technical/platform/sandbox-adapter.md`.
- [ ] Verify: every AC command, `make check`, self-review of the full diff.
- [ ] RESULT.json filled, PR opened.

## Decisions
- No Docker SDK module: `go.mod`/`go.sum` are outside this ticket's lock units, and the SDK pulls a large module tree. `pkg/lib/sandbox` speaks the Docker Engine HTTP API over the unix socket (`DOCKER_HOST`) with `net/http` and a hijacked connection for exec streams. Same vendor (Docker Engine API), no lock escape, no go.mod conflict with parallel tickets.
- One internal docker network per session (`qa-sandbox-<run>`) instead of one shared `qa-sandbox`: the sandbox container has no route out and can reach only its own egress proxy, never another session's. The proxy sidecar is attached to the internal network and to the default bridge.
- Write scope inside `Exec` is enforced after the command: changed paths are computed from git against the Start commit (own index file, so the agent's index is untouched); every path is evaluated as write/delete with its realpath; violators are reverted and `Exec` returns the output with `ErrPolicyDenied` (reason `outside_write_scope: <path>`). Pre-checks cover exec argv, `WriteFile` and `ReadOnly`.
- Default policy when none is injected: `ScopePolicy(spec.WriteScope)` (deny by default, `.git` never writable). A real OPA policy is passed in `Options.Policy`.
- `Diff()` returns `common.DiffResult` (`renamed` status, `Path` + `OldPath`, as the shared type defines). `ChangedPaths()` on the sessions returns git's letters (`R`) with the realpath of each path and of the old path (AC-5 wording).
- Timeout: a command past `TimeoutMin` (or the smaller `ExecOptions.TimeoutSec`) kills the whole container (docker) or process group (host); the session is finished (`ErrClosed` afterwards), exit code -1, error `ErrTimeout`.
- Labels `forge-qa.run=<runId>` (implementer note) and `qa-run=<runId>` (AC-4 text) are both set.
- AC-1 names `ghcr.io/forge-qa/skill-go:1` and `fixtures/qa/go-service`; neither exists on `main` and the fixture is outside my locks. Integration tests use `QA_SANDBOX_TEST_IMAGE` (default `golang:1.23`) and build a go-service fixture from `pkg/lib/sandbox/testdata`.
- Host mode cannot enforce egress or mounts; it logs a warning and says so in the docs.
- Config keys are read from the environment (`QA_SANDBOX_KIND`, `QA_SANDBOX_IMAGE_PULL_POLICY`, `QA_SANDBOX_EGRESS_ALLOW`, `QA_ENV`); they already exist in `FORGEQA/spec/CONFIG-KEYS.md`, and the live `CONFIG-KEYS.md` is not on `main`, so nothing is edited there.
- The ledger entry (`kind=sandbox`, `wall_ms`) is written on Close from the run identity carried by `sandbox.WithRun(ctx, ...)`.

## Blockers
- None yet.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled at the end -->

## Review
<!-- filled before the PR -->
