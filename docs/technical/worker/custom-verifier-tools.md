---
title: Custom verifier tools
ticket: W-031
audience: technical
related: [P-017, P-018, W-018]
updated: 2026-10-07
---
# Custom verifier tools

Some acceptance criteria need a check that no skill covers: diffing SIP headers, comparing two exports, replaying a queue and counting what came out. The QA agent (or a person) writes a small tool under `tests/tools/<name>/` with a manifest. `pkg/lib/verifiers` runs it in the sandbox with declared inputs and a network policy, turns what it wrote into `TestResult`s and evidence, and tells the learner it was used. A tool nobody approved yet never decides a verdict: its result is RISK.

The `custom-verifier` skill (`skills/custom-verifier`) teaches the worker how to author one. Stage S09 runs it, S10 reads the outcome, and the learner (W-026) turns repeated verifiers into skills.

## How it works

```mermaid
flowchart TD
  A[verifier.json + tool in tests/tools/name] --> L[Load: validate, fingerprint folder]
  L --> RG[Register in qa_custom_verifiers, approved=false]
  RG --> R[Runner.Run in sandbox session]
  R --> I[inputs present? fingerprint matches workspace?]
  I --> N[network policy: needs.network and url inputs]
  N -->|host denied| E1[error: network_denied, tool never starts]
  N -->|allowed| X[Exec entry in tests/tools/name, timeout]
  X --> C[collect declared outputs]
  C --> V[junit to TestResults, json assert evaluated in Go]
  V --> AP{approved?}
  AP -->|no| RISK[outcome risk: unapproved_verifier]
  AP -->|yes| OUT[outcome pass or fail]
  RISK --> LR[learner.VerifierUsed]
  OUT --> LR
  E1 --> LR
```

**The manifest.** `tests/tools/<name>/verifier.json`; the folder name equals `name`.

| Key | Meaning |
|---|---|
| `name`, `version`, `description` | Kebab-case name (the folder), free version and text. |
| `language`, `entry` | `go`, `python`, `node` or `bash`, and the entry file inside the folder. The runner starts `go run`, `python3`, `node` or `bash` on it, with the folder as working directory. |
| `inputs[]` | `{name, kind, required}`; `kind` is `file` or `artifact` (a workspace path), `url`, or `env` (a value). |
| `outputs[]` | `{name, kind, path, assert?}`; `kind` is `junit`, `json` or `text`; `path` is relative to the folder. |
| `outputs[].assert[]` | `{path, op, expected}` on a json output, evaluated in Go. |
| `assertions[]` | Free text: what a pass proves. |
| `timeoutSeconds` | Default 60, at most 3600. |
| `needs` | `tools[]` (binaries the tool calls) and `network[]` (hosts it may reach). |

`approved` and `fingerprint` keys in the file are never read. Unknown keys are ignored, so a manifest may carry authoring metadata.

**What the tool sees.** Each input is in `VERIFIER_INPUT_<NAME>`; a file or artifact path is made relative to the tool folder. Each declared output path is in `VERIFIER_OUTPUT_<NAME>`, and `VERIFIER_NAME` is the verifier name. Exit code 0 means the check passed, 1 means it found a difference; any other code is a crash.

**Output conversion.**

| Output | Becomes |
|---|---|
| `junit` | One `TestResult` per test case: `failure` is fail, `error` is error, `skipped` is skipped. The message is redacted and clipped to 500 bytes. Both `<testsuites>` and a single `<testsuite>` root work. |
| `json` with `assert` | One `TestResult` per assertion. A failure message shows what differed: `expected 0 got 2`. |
| `json` without `assert`, `text` | Evidence only. |

Assertion operators: `=`, `==`, `!=`, `<`, `<=`, `>`, `>=` (numbers), `contains` (substring, array element, object key) and `exists`. Paths are a JSONPath subset: `$.a.b`, `$.a[0]`, `$['a b']`. A missing path fails the assertion with a message saying so. When no output yields a test, one test named after the verifier takes its status from the exit code.

**Evidence.** Every declared output that exists is returned in `Result.Evidence` (bytes and SHA-256) and referenced from `Suite.Artifacts` as `verifiers/<name>/<path>`. The caller stores the bytes in the evidence bundle.

**Outcomes.** `Result.Outcome` is what S10 reads; `TestStatus` has no risk value.

| Outcome | When |
|---|---|
| `pass`, `fail` | The tool gave a verdict and the verifier is approved. |
| `risk` | The tool gave a verdict but the verifier is not approved: reason `unapproved_verifier`. `Suite.Status` still shows what the tool said. |
| `error` | The verifier could not give a verdict. Never a product fail. See the reasons below. |

**Registration and approval.** `Load` fingerprints the folder (SHA-256 over sorted paths and contents; `out/`, declared outputs and interpreter caches excluded; `verifier.json` is hashed without `approved` and `fingerprint`). `Runner.Register` stores the registered form (`Manifest.Common()`, checked against `schemas/verifier-manifest.json`) with `approved=false`. Approval belongs to a fingerprint: editing any file in the folder registers it again unapproved. Before it executes anything, `Run` hashes the folder as it is in the sandbox and refuses with `fingerprint_mismatch` when it differs from the loaded manifest, so an approval always covers the code that runs. Approving is A-022's endpoint; `Registry.Approve` is the call it makes. `verifiers.requireApproval` defaults to true; `Options.AllowUnapproved` is its inverse and turns the RISK off.

**Network.** `ports.Session` does not expose the egress list, so the runner asks a `ports.Policy` (`Options.Policy`, or `sandbox.ScopePolicy` over `Options.EgressAllow`) with `kind=network` for every host in `needs.network` and in `url` inputs before it starts the tool. One denial ends the run: `error`, reason `network_denied`, tool not started. An empty allow-list denies everything. In the docker sandbox the egress proxy also blocks the connection itself; a tool that prints the proxy's refusal (`egress to this host is not allowed`) and fails gets the same reason.

**Learner signal.** After every run past the manifest and input checks the runner calls `Learner.VerifierUsed(ctx, Usage)` with the manifest, the `sandbox.RunInfo` from the context, the outcome, the reason and whether it was approved. W-026 implements `Learner` and proposes a skill after repeated use. A slow learner is the caller's concern: the call is synchronous and its result is ignored.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `verifiers.Load(path) (Manifest, error)` | A `verifier.json` path or its folder. `ErrNotFound` when absent, `ErrInvalid` for a bad manifest. |
| Go | `verifiers.New(Options).Run(ctx, session, manifest, inputs) (Result, error)` | The error is for a bad call; everything else is a `Result`. |
| Go | `Runner.Register(ctx, manifest)` | Registers or refreshes; keeps approval only for an unchanged fingerprint. |
| Go | `Registry`, `MemRegistry` | The `qa_custom_verifiers` store. The table implementation arrives with A-022. |
| Go | `Learner`, `LearnerFunc`, `Usage` | The seam to W-026. |
| Port | `verifiers.NewPort(runner)` (`ports.Verifiers`) | `Load` returns the registered form; `Run` looks the manifest up by name. An unapproved verifier returns status `error` with `unapproved_verifier` in the attempt error, because a `SuiteResult` cannot say RISK. A name that was never loaded is an error result with `tool_missing`. |
| Skill | `skills/custom-verifier` | `skill.yaml`, `SKILL.md`, templates and the `sip-header-diff` example. |

The sandbox write scope must allow the tool to write under `tests/tools/<name>/`.

## Data

Table `qa_custom_verifiers` (migration 004): `project_id`, `name`, `path` (`tests/tools/<name>/verifier.json`), `manifest` (JSONB, validated against `verifier-manifest`), `fingerprint`, `approved`. This ticket adds no migration and no API; A-022 exposes the list and the approval.

## Configuration

| Key | Default | Notes |
|---|---|---|
| `verifiers.requireApproval` | `true` | `Options.AllowUnapproved` is the inverse. No new key file is edited. |
| Project egress allow-list | none | `Options.EgressAllow` or `Options.Policy`. |

## Failure modes

| Reason | Outcome | When |
|---|---|---|
| `network_denied` | error | A host in `needs.network` or a url input is not on the allow-list, or the egress proxy refused the tool. |
| `unapproved_verifier` | risk | The verifier is not approved (new, edited, or never approved). |
| `timeout` | error | No result within `timeoutSeconds`. The session is closed by the sandbox. |
| `tool_failed` | error | Exit code above 1, or non-zero exit with no outputs. A clipped, redacted stderr tail is in `Detail`. |
| `output_missing` | error | A declared output was not written. |
| `output_invalid` | error | A junit output is not valid XML, or a json output is not valid JSON. |
| `input_missing` | error | A required input was not given, or a file input is not in the workspace. |
| `tool_missing` | error | The verifier folder is not in the workspace. |
| `fingerprint_mismatch` | error | The folder in the workspace differs from the loaded manifest. |
| `policy_denied` | error | The tool wrote outside the write scope; the sandbox reverted it. |

## Observability

One line per run, `verifier_run`, with `verifier`, `outcome`, `reason`, `approved` and `duration_ms`, plus the standard request fields. Tool output, evidence bytes and input values are never logged.

## How to run it

```bash
go test ./pkg/lib/verifiers/...                      # unit and sandbox cases (host sandbox, needs git and python3)
go test -tags integration ./pkg/lib/verifiers/...    # adds the end-to-end walk through the port
```

The worked example is `skills/custom-verifier/examples/sip-header-diff/`; its two input traces for the tests are in `pkg/lib/verifiers/testdata/traces/`.
