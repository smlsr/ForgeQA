---
title: Sandbox adapter
ticket: P-017
audience: technical
related: [P-018, P-004, I-004, F-001]
updated: 2026-10-06
---
# Sandbox adapter

`pkg/lib/sandbox` implements the `ports.Sandbox` port. Authoring, execution, the code brief and skill self-tests run model-written code against a target repository; this package gives that code an isolated workspace with the repository at a ref, resource limits, an egress allow-list, a policy check on every write, exec and delete, and artifact collection. Two implementations ship here: `docker` for every real run and `host` for development. A third and fourth (`k8s-job`, `forge`) belong to I-004 and F-001 and implement the same port. `sandbox.Fake` is the in-memory double for stage tests.

## How it works

```mermaid
flowchart LR
  stage[stage code] -->|Start, Exec, WriteFile, Diff, Collect| session[sandbox.Session]
  session -->|Evaluate: exec, write, delete| policy[ports.Policy]
  session --> backend{backend}
  backend -->|docker| box[sandbox container]
  backend -->|host| tmp[temp directory]
  box -->|HTTP_PROXY only| proxy[qa-egress sidecar]
  proxy -->|allow-listed hosts| net((internet))
  session -->|wall_ms on Close| ledger[ports.LedgerSink]
```

The session core is shared. A backend only knows how to run one command, resolve realpaths, and release what it created. Everything below is therefore identical in docker and host mode.

**Start.** `Start` validates the Spec, creates the workspace, clones `RepoURL` at `Ref` (or, with no `RepoURL`, makes an empty git baseline) and records the commit that every later `Diff` is measured against. A `file://` or plain-path `RepoURL` is mounted read-only into the container and cloned from there. An `http(s)` `RepoURL` is cloned through the egress proxy, so its host must be in `EgressAllow`; when `Options.GitToken` is set, the token is written to `/run/secrets/git-token` (mode 0600) with a tiny `GIT_ASKPASS` script, used for the clone, and both files are removed before `Start` returns.

**Docker isolation.** Each session gets its own internal docker network (`qa-sandbox-<id>`, no route out) holding two containers.

| Container | What it is |
|---|---|
| sandbox | `Spec.Image`, user 10001, read-only root file system, tmpfs at `/workspace`, `/tmp` and `/run/secrets`, all capabilities dropped, `no-new-privileges`, default seccomp, pids limit 512, `nofile` ulimit, memory (no swap) and CPU from the Spec, `docker-init` as PID 1. Spec mounts are bind mounts, read-only when the mount says so. |
| `qa-egress` | `cmd/qa-egress` from `images/qa-egress`. Attached to the internal network (alias `qa-egress`) and to the default bridge. Read-only, no capabilities. |

The sandbox's only neighbour is the proxy, and `HTTP_PROXY`, `HTTPS_PROXY` (both cases) point at it. The proxy allows exact hosts and `*.suffix` (subdomains only, not the apex) and answers anything else with `403` and a `warn` line `egress_denied` with the host and the run id. When the session ends, denied hosts are copied into the session log, because the proxy's own log leaves with its container.

**Policy and write scope.** Before an exec, a `WriteFile` or a delete, the session calls `Policy.Evaluate` with kind `exec`, `write` or `delete`, the path and its realpath. A denial returns an error that satisfies `errors.Is(err, ports.ErrPolicyDenied)`; `errors.As` to `*sandbox.DeniedError` gives the reasons, for example `outside_write_scope: src/main.go`. A policy that errors denies with `policy_error`. When `Options.Policy` is nil the session uses `sandbox.ScopePolicy(spec.WriteScope, spec.EgressAllow)`: deny by default, allow only inside `WriteScope.Allow`, never inside `Deny`, never `.git`, never outside the workspace.

A command can write anywhere it can reach, so the scope is also enforced after each `Exec`. The session stages the workspace into a private git index, diffs it against the baseline commit, and evaluates every changed path (new path as `write`, old path of a rename and deleted paths as `delete`) with its symlink-resolved realpath. Paths the policy refuses are reverted, the denial is logged with its reasons, and `Exec` returns the command's output together with the denial. A symlink inside the scope that points outside it is refused for the same reason. `ReadOnly` turns every change into a denial. `.git/info/exclude` is emptied before each check so a path cannot hide there.

```mermaid
sequenceDiagram
  participant S as Stage
  participant X as Session
  participant P as Policy
  participant B as Backend
  S->>X: Exec(argv)
  X->>P: Evaluate(exec)
  P-->>X: allow
  X->>B: run(argv), limited by the timeout
  B-->>X: exit code, output
  X->>B: stage workspace, diff against baseline
  X->>P: Evaluate(write or delete) per changed path
  P-->>X: deny src/main.go
  X->>B: revert src/main.go
  X-->>S: output + ErrPolicyDenied (outside_write_scope)
```

**Timeout.** A command runs for at most `TimeoutMin` minutes (default 10), or `ExecOptions.TimeoutSec` when that is shorter. On expiry the whole container (docker) or process group (host) is killed and removed, `Exec` returns `ExitCode -1` and `ErrTimeout`, and the session is finished: later calls return `ports.ErrClosed`. A cancelled context ends the session the same way, because Docker cannot signal one exec.

**Diff and Collect.** `Diff` returns the unified patch and the changed files with status `added`, `modified`, `deleted` or `renamed` (a rename is one entry with `Path` and `OldPath`). It sees changes the command committed itself, because it compares with the baseline commit, not `HEAD`. `Session.ChangedPaths` returns the same changes with git's own letters (`A`, `M`, `D`, `R`) and the realpath of the path and of the old path. `Collect(globs)` returns every regular file outside `.git` that matches a glob (`*` within a directory, `**` across directories) with its SHA-256 and bytes.

**Ledger.** `Close` appends one `kind=sandbox` entry with `wall_ms` to `Options.Ledger`. Pass the run with `sandbox.WithRun(ctx, RunInfo{...})` so the entry and the logs carry the project, run, stage and ticket.

## Interfaces

```go
sb, err := sandbox.New(sandbox.Options{Policy: opa, Ledger: ledger, GitToken: scmToken})
ctx = sandbox.WithRun(ctx, sandbox.RunInfo{ProjectID: p, RunID: r, Stage: "S09"})
s, err := sb.Start(ctx, common.SandboxSpec{
    Image: "ghcr.io/forge-qa/skill-go:1", RepoURL: url, Ref: "main",
    WriteScope: common.WriteScope{Allow: []string{"tests/**"}},
    EgressAllow: []string{"proxy.golang.org"},
})
defer s.Close(ctx)
out, err := s.Exec(ctx, []string{"go", "test", "./..."}, common.ExecOptions{})
```

- `Spec.Env` never carries secrets: names that look like one (`TOKEN`, `SECRET`, `PASSWORD`, `CREDENTIAL`, `API_KEY`, `*_KEY`) are rejected with `ErrInvalid`, as are the proxy and git variables the sandbox sets itself. Secrets are 0600 files in `/run/secrets`, removed after use.
- `Spec.TimeoutMin`, `CPUMilli` and `MemMiB` default to 10, 1000 and 2048. `RepoURL` accepts `https`, `http`, `file` or a local path, never credentials in the URL. `Ref` must be a branch, tag or commit name.
- A mount whose target is `/workspace` replaces the tmpfs workspace; it cannot be combined with `RepoURL`. `/proc`, `/sys`, `/dev`, `/run/secrets` and `/mnt/repo-src` are reserved.
- `sandbox.Fake` is `fakes.Sandbox`: it records calls, returns scripted `Exec` results (`OnExec`) and consults a `ports.Policy` when one is set. `portstest.SandboxSuite` passes against the fake, the host sandbox and (integration) the docker sandbox.

## Data

None. The only record is the ledger entry above; the package owns no table and no migration.

## Config keys

| Key | Default | Meaning |
|---|---|---|
| `QA_SANDBOX_KIND` | `docker` | `docker` or `host`. `k8s-job` and `forge` are valid kinds but have no implementation in this package. |
| `QA_SANDBOX_IMAGE_PULL_POLICY` | `if-not-present` | `if-not-present`, `always` or `never`. Applies to the sandbox image and the egress image. |
| `QA_SANDBOX_EGRESS_ALLOW` | empty | Comma-separated hosts used when a Spec has no `EgressAllow`. Empty denies all egress. The proxy reads the same key. |
| `QA_ENV` | unset | `prod` (or `production`) makes the host sandbox refuse to start. |

`Options.Docker` also takes the engine address (default `DOCKER_HOST`, then `/var/run/docker.sock`), the egress image (default `forge-qa/qa-egress:dev`; build it with `docker build -f images/qa-egress/Dockerfile .`), the uid and the workspace size. `cmd/qa-egress` reads `QA_SANDBOX_EGRESS_ALLOW`, `QA_RUN_ID` and `QA_EGRESS_ADDR` (default `:3128`).

## Failure modes

| Symptom | Cause and what happens |
|---|---|
| `Start` fails with "docker is not reachable" | No engine at `DOCKER_HOST`. Nothing was created. |
| `Start` fails and mentions `images/qa-egress/Dockerfile` | The egress image is missing and could not be pulled. |
| `Start` fails and no container is left | Any step after the network was created removes the proxy, the sandbox and the network before returning. |
| `Exec` returns `ErrPolicyDenied` with output | The command ran, but a change was outside the scope. The change is reverted; the output is still returned. |
| `Exec` returns `ErrTimeout` | Killed after the limit. The session is gone. Collect artifacts before the next command if you need them. |
| `realpath exit 1 ... GNU coreutils` | The image uses busybox. The docker sandbox needs GNU `realpath`, `find`, `git` and `sh` in the image. |
| `Start` returns `ErrHostModeInProd` | `QA_ENV=prod` with `QA_SANDBOX_KIND=host`. Intentional. |

Known limits. The workspace is a memory-backed tmpfs (1 GiB by default), so a large repository counts against the memory limit. Files ignored by the repository's `.gitignore` are neither diffed nor scope-checked: they are treated as generated output. Host mode has no isolation: no limits, no proxy, no mounts, and the environment is scrubbed to `PATH` plus what the Spec passes in; it logs `sandbox_host_mode_does_not_enforce_mounts_or_egress` when the Spec asks for either.

## Observability

Logs go through `pkg/util/log`, carry `session_id` and, when the context has them, `project_id`, `run_id` and `stage`. Messages: `sandbox_started`, `sandbox_closed` (with `wall_ms`), `sandbox_policy_denied` (with `op` and `reasons`), `sandbox_exec_timeout`, `sandbox_egress_denied` (with `host`), `sandbox_ledger_failed`, `sandbox_revert_failed`. Commands, arguments, file contents and artifact bytes are never logged. The proxy logs `egress_listening`, `egress_denied`, `egress_dial_failed` as JSON on stdout. `Session.EgressLog` returns the proxy log of a running docker session. Every container and network carries the labels `qa-run=<runId>`, `forge-qa.run=<runId>`, `forge-qa.session` and `forge-qa.role`, so a leak shows up with `docker ps -a --filter label=qa-run=<runId>`.

## How to run it

```bash
go test ./pkg/lib/sandbox/... ./cmd/qa-egress/...                     # unit tests: host mode, fake engine, proxy
go test -tags integration ./pkg/lib/sandbox/... ./cmd/qa-egress/...   # adds the docker tests
```

The integration tests need a docker engine, the image named by `QA_SANDBOX_TEST_IMAGE` (default `golang:1.23`; it needs `git`, `curl` and GNU coreutils) and, for the egress test, access to `proxy.golang.org`. They skip when docker is not reachable and build `forge-qa/qa-egress:dev` when it is missing.
