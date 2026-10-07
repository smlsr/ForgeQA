---
ticket: P-017
prompt: Implement P-017
branch: warp/P-017-FQA-247
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T23:20
---
# P-017 — Sandbox adapter: interface, docker impl, host dev mode, egress and write scope

## Goal
`pkg/lib/sandbox` implements `ports.Sandbox` for docker (internal network, egress proxy sidecar, non-root, read-only rootfs, limits) and for host dev mode, with policy checks on every exec/write/delete, rename-aware `Diff`, artifact collection, wall-time ledgering and a `Fake`; `cmd/qa-egress` is the allow-list CONNECT proxy.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestSandbox_AC1_dockerStartExecClose` (integration, docker) | `go test -tags integration ./pkg/lib/sandbox/... ./cmd/qa-egress/...` | pass |
| AC-2 | `TestSandbox_AC2_writeOutsideScopeDenied` (integration), `TestHost_AC2_writeOutsideScopeDenied` | same | pass |
| AC-3 | `TestSandbox_AC3_egressAllowListOnly` (integration), `TestEgress_AC3_deniesUnlistedHostAndLogsIt`, `TestEgress_AC3_connectAllowedHostTunnels` | same | pass |
| AC-4 | `TestSandbox_AC4_timeoutKillsAndRemoves` (integration), `TestHost_AC4_timeoutKillsCommand` | same | pass |
| AC-5 | `TestSandbox_AC5_renameReportsBothPaths` (integration), `TestHost_AC5_renameReportsBothPaths` | same | pass |
| AC-6 | whole `integration` run + `TestSandbox_AC6_hostModeRefusedInProd`, `TestFake_AC6_*` | same | pass |

## Files (all inside my lock units)
- `pkg/lib/sandbox/` — Options, Spec validation, ScopePolicy, shared session (policy gate, post-exec scope check and revert, git-based Diff, Collect, ledger), host and docker backends, minimal Docker Engine API client, Fake.
- `cmd/qa-egress/` — allow-list HTTP CONNECT/forward proxy.
- `images/qa-egress/Dockerfile` — distroless image of the proxy.
- `docs/technical/platform/sandbox-adapter.md`.
- `tasks/P-017/`.

## Steps
- [x] 1. Plan.
- [x] 2. `cmd/qa-egress` proxy + unit tests (AC-3 proxy half).
- [x] 3. Shared session core, ScopePolicy, host backend, Fake + unit tests (AC-2/4/5/6 host half).
- [x] 4. Docker Engine client and docker backend; integration tests (AC-1..AC-6).
- [x] 5. Registry wiring: not done (see Decisions).
- [x] Docs: `docs/technical/platform/sandbox-adapter.md`.
- [x] Verify: every AC command, `make check`, self-review of the full diff.
- [x] RESULT.json filled, PR opened.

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
- `Fake` is an alias of `fakes.Sandbox` from P-018: it already records `Exec` calls, scripts results and consults a policy, so a second copy would drift.
- No `r.Register(ports.KindSandbox, ...)` line in `cmd/*/wire.go`: a registry constructor gets only `getenv`, so it cannot receive the `Policy` or `LedgerSink` the sandbox must use. `sandbox.NewPort` exists for the day wiring passes deps; the stage wiring ticket calls `sandbox.New(Options{Policy, Ledger, GitToken})`. Recorded in RESULT.json `openQuestions`.
- `Diff()` status for a rename is `renamed` with `Path` and `OldPath` (the `common.ChangedFile` contract), while AC-5's "status R" is met by `Session.ChangedPaths()`. Recorded in `assumptions`.
- Files git ignores are not diffed or scope-checked (generated output such as caches); `.git/info/exclude` is emptied before each check so it cannot hide a write.
- The sandbox image needs GNU `realpath`, `find`, `git`, `sh`; the docker sandbox says so in the error when `realpath` fails.

## Blockers
- None for the ACs. The ticket's image `ghcr.io/forge-qa/skill-go:1` and the fixture `fixtures/qa/go-service` are not on `main`; integration tests use `golang:1.23` and `pkg/lib/sandbox/testdata/go-service`. When the image is published, run `QA_SANDBOX_TEST_IMAGE=ghcr.io/forge-qa/skill-go:1 go test -tags integration ./pkg/lib/sandbox/...`.

## Re-plans
### Re-plan 1 (22:12): no Docker SDK
`go get github.com/docker/docker` edits `go.mod` and `go.sum`, outside this ticket's lock units. Reverted before commit; the docker backend speaks the Engine HTTP API itself (`dockerapi.go`). Lesson: `tasks/lessons/platform--P-017--dont-add-go-modules-outside-the-lock.md`.

### Re-plan 2 (22:50): flaky container-to-container traffic
Integration runs began to time out when a sandbox connected to its proxy. Cause was environmental: the VM's legacy iptables `FORWARD` chain had policy DROP while Docker 29 installs its rules with the nft backend, so user-defined bridges could not carry traffic (`docker0` could). `iptables-legacy -P FORWARD ACCEPT` fixed it for the VM; a plain `docker run` pair of busybox containers on a user network reproduced and then passed. Not a product change. Separately, `portstest.SandboxSuite` leaves its sessions open, which leaked containers and networks until the test wrapper `closing` was added (`tasks/lessons/platform--P-017--conformance-suites-leave-sessions-open.md`).

## Verification
Commands run from the repo root in the worktree.
- AC-1..AC-6 command as written: `go test -tags integration ./pkg/lib/sandbox/... ./cmd/qa-egress/...` with Docker 29.8 (image `golang:1.23`, egress image built from `images/qa-egress/Dockerfile`): `ok pkg/lib/sandbox 33-36s`, `ok cmd/qa-egress`; 8 consecutive runs passed, 1 other run failed without captured output and was not reproduced (see Re-plan 2 for the one environment fault found). After each run: 0 containers with label `forge-qa.role`, 0 `qa-sandbox-*` networks, 0 temp dirs.
- Without the tag (what `make check` runs): `go test -race -count=1 -cover ./pkg/lib/sandbox/ ./cmd/qa-egress/` 85.5% and 84.4% statements; `-count=15` over the host, fake-engine and policy tests is stable.
- AC-1 (docker): `TestSandbox_AC1_dockerStartExecClose` `go test ./...` exit 0, stdout `ok`, two containers while running, none after Close. NFR-1: `TestSandbox_NFR1_firstExecWithinFiveSeconds` start to first Exec 0.42-1.1 s with cached images.
- AC-2: `TestSandbox_AC2_writeOutsideScopeDenied` (docker), `TestHost_AC2_writeOutsideScopeDenied`: `ErrPolicyDenied` with `outside_write_scope: src/main.go`, file reverted, `Diff` has no entry, denial logged with run id. Symlink and `.git/info/exclude` bypasses are tests too.
- AC-3: `TestSandbox_AC3_egressAllowListOnly`: `curl -s https://example.com` exit 56 (proxy 403), `go mod download golang.org/x/text@v0.14.0` exit 0, proxy log lists `example.com` as denied and not `proxy.golang.org`. `TestEgress_AC3_*` cover the proxy itself.
- AC-4: `TestSandbox_AC4_timeoutKillsAndRemoves`: exit -1, `ErrTimeout`, zero containers and zero networks for label `qa-run=<run>` after the timeout and after Close; host and fake-engine variants.
- AC-5: `TestSandbox_AC5_renameReportsBothPaths`, `TestHost_AC5_renameReportsBothPaths`: one `R` entry with old and new realpath; `Diff` reports `renamed` with `OldPath`.
- AC-6: integration run above covers start, exec, policy deny, egress, timeout, diff, collect; `TestSandbox_AC6_hostModeRefusedInProd`; `TestFake_AC6_*` and `portstest.SandboxSuite` against Fake, host and docker.
- `make check` (gates: fmt-check, vet, lint, test, forbidden, docs-check and MkDocs build and link check, frontend turbo 33/33, schemas) exit 0 with node 22.22 on PATH; `make ci-gitleaks` no leaks.
- Behaviour diff vs `origin/main`: none; every package is new. `git diff --stat origin/main -- go.mod go.sum` is empty.

## Review
Adds `pkg/lib/sandbox` (shared session, docker and host backends, scope policy, Fake alias), `cmd/qa-egress` with its image, the technical page and two lessons. Risks: the docker backend depends on GNU coreutils in the image and on `docker-init`; the workspace tmpfs counts against the memory limit; ignored files are outside the scope check (documented); timeouts end the session (documented). Follow-ups: stage wiring builds `sandbox.New` with the OPA policy and ledger (W-001 and stage tickets); I-004 and F-001 add `k8s-job` and `forge`; publish `ghcr.io/forge-qa/skill-go:1` and run the integration tests against it. Lessons written: 2.
