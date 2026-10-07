---
title: Policy engine
ticket: P-016
audience: technical
related: [P-004, P-018, P-017, P-001]
updated: 2026-10-06
---
# Policy engine

`pkg/lib/policy` answers one question for the sandbox: may this write, exec, network call or delete happen? It embeds OPA, evaluates `policies/qa.rego` and implements `ports.Policy`. It denies by default and fails closed: if evaluation breaks for any reason the answer is deny with reason `policy_error`. It is the first of three enforcement layers; the integrity check and review sit behind it. The same rego file runs standalone here and, appended to F-181, inside Forge.

## How it works

```mermaid
sequenceDiagram
  participant S as sandbox adapter (P-017)
  participant M as policy.Middleware
  participant E as policy.Engine
  participant O as OPA prepared query
  S->>M: Write(path) / Exec(argv) / Network(host) / Delete(path)
  M->>M: resolve real path (symlinks, dangling links)
  M->>E: Evaluate(PolicyInput)
  E->>E: relativise paths, merge overlay and run's skill grants into input.scope
  E->>O: data.forge.qa.decision
  O-->>E: {allow, reasons}
  E-->>M: PolicyDecision
  M-->>S: nil, or *DeniedError (matches ports.ErrPolicyDenied)
```

`New` compiles `policies/qa.rego` and loads `policies/data.json` once (both are embedded through `policies/embed.go`). Each `Evaluate` builds an input document, runs the prepared query and decodes the decision. Because the overlay and the run's skills are merged into `input.scope` per call, one engine serves every project and run; `Engine.WithOverlay` derives a per-project engine that shares the compiled query.

**Write and delete.** The real path (repository-relative; the engine makes an absolute path relative to its root) must match an allow glob (`writeScope.allow` plus the selected skills' `outputPaths`) and no deny glob. Regardless of scope, writes to `.git`, to CI config and to lockfiles are denied unless the overlay or a skill names them, and deleting a test file is always denied. A link `tests/link.go` that resolves to `src/x.go` is judged as `src/x.go`.

**Exec.** The program (basename of `argv[0]`) must be in `base_commands` (go, node, pnpm, python, python3, pytest, make, git, rm) or in the union of the selected skills' declared commands. `git` is limited to read-only subcommands and `git push` is denied unless the context carries `policy.WithHarnessCommit`. `rm` may only target `/tmp/qa-*`. A command string with shell chaining or redirection is denied.

**Network.** The host must match `sandbox.egressAllow` or a selected skill's `requires.network`.

The rule list, reason codes and overlay format are in `policies/README.md`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Policy.Evaluate(ctx, PolicyInput) (PolicyDecision, error)` | Implemented by `*policy.Engine`; suite `portstest.PolicySuite` runs in its tests. |
| Go | `policy.New(opts...) *Engine` | Options `WithOverlay`, `WithRoot`, `WithRego`, `WithData`. Never returns nil; `Ready()` reports a load failure. |
| Go | `policy.OverlayFromConfig(cfg, egressAllow, skills...)`, `GrantFromManifest` | Build the overlay from `qa.yaml` and skill manifests. |
| Go | `policy.NewMiddleware(policy, run, root)` | Hooks `Write`, `Delete`, `Exec`, `Network`, `Check`; used by the sandbox adapter (P-017) and `forge-qa integrity`. |
| Go | `policy.WithHarnessCommit(ctx)` | Marks the harness commit step, the only caller that may `git push`. |
| Rego | `data.forge.qa.decision` | `{allow, reasons}`. |

## Data

No tables or migrations. Base lists live in `policies/data.json` under `data.forge.qa_data` (separate from the rules so lookups stay fast). Callers pass `PolicyInput.RealPath` computed with `fsx.RealPath`; `Middleware` does this and also follows a dangling symlink, which `fsx.RealPath` stops short of.

## Configuration

No new config keys. The overlay comes from existing keys: `writeScope.allow`, `writeScope.deny` (qa.yaml) and `sandbox.egressAllow`, plus skill manifest fields `outputPaths`, `execution.command`, `requires.tools` and `requires.network`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| `qa.rego` or `data.json` does not compile or parse | Every `Evaluate` returns Allow=false, reasons `[policy_error]` and the error | `error` log "policy evaluation failed; denying" with `policy_reason=policy_error`; `Engine.Ready()` returns the cause |
| Evaluation error, cancelled context, panic, undefined or malformed decision | Same denial for that call | Same log line |
| Workspace root cannot be resolved | Engine denies everything | Same log line |
| Real path cannot be resolved (loop, NUL byte) | `Middleware` returns a `*DeniedError` with reason `realpath_error` | `DeniedError.Error()` |
| Absolute path outside the root | `outside_write_scope` | Reasons list the path |

## Observability

A failed evaluation logs one `error` line through `pkg/util/log` (`kind`, `policy_reason`, error text; no paths, commands or file bodies) with the request fields of the context. Denials are not logged by the engine; callers decide, using `DeniedError.Decision.Reasons`. Evaluation takes well under 1 ms (p95 asserted by `TestPolicy_NFR1_EvaluateP95UnderOneMillisecond`).

## Run and test locally

```bash
go test ./pkg/lib/policy/...        # Go tests, including the 57 rego cases in process
opa test policies/ -v               # the same cases with the opa CLI
make rego-test                      # what make check runs (opa on PATH, else go run at OPA_VERSION)
```
