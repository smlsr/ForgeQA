---
title: twoway driver, route catalog and artifact ingestion
ticket: V-005
audience: technical
related: [V-004, P-017, P-018, K-013]
updated: 2026-10-07
---
# twoway driver, route catalog and artifact ingestion

`pkg/lib/voice/twoway/driver` places one voice call with the ADDI `twoway` tool inside a sandbox session and brings the result back: the call ids, the native test results from JUnit, and one bucket object per registered artifact, stored as evidence. It also owns the route catalog that decides which behaviour a call exercises and whether it costs vendor money. It sits between the template compiler (V-004, which writes the template) and the agent-side assertions and replay (which read the artifacts).

## How it works

```mermaid
sequenceDiagram
  participant S as caller (S09 voice skill)
  participant D as Driver.Run
  participant X as sandbox Session
  participant T as gotestsum + twoway
  participant B as bucket (disk or GCS)
  participant E as Evidence
  S->>D: RunSpec{route, wavKey, templateKey}
  D->>D: Lookup route, cost gate (costly_skill approval)
  D->>X: WriteFile in.wav, template.json
  D->>D: lease a free -listen port, unique -out prefix
  D->>X: Exec gotestsum ... -- twoway -gotest ...
  X->>T: run (waits for STATS, up to 480 s)
  T->>B: TRANSCRIPT, STATS, QA, SCORE objects
  X-->>D: stdout (TransactionID, ServerCID, ClientCID), exit code
  D->>X: ReadFile e2e-report-name.xml
  D->>B: read tid + objectSuffix for every registry row
  D->>E: Save in.wav, recording, junit, log, artifacts
  D-->>S: Result (native results, artifacts, missing, hint)
```

1. **Route.** `RunSpec.Route` is a route user or dest of the catalog (`qa_voice_routes`). The route must be enabled in `Config.Env` (`ci`, `local` or `staging`).
2. **Cost gate.** A route of cost class `high` needs `QA_ALLOW_COSTLY_SKILLS=true` or a granted `costly_skill` approval. Without either, `Run` opens the approval (subject: the route, payload: route and cost class), places no call and returns an `*ApprovalRequiredError` (matches `ErrApprovalRequired`) with the approval id. Once a person approves it, run again with `RunSpec.ApprovalID`. A pending, rejected or foreign approval is refused.
3. **Inputs.** The WAV and the compiled template are read from the object store by key and written into the session under `<WorkDir>/<run id>/` (default `.qa-voice/`). The sandbox write scope must allow that directory.
4. **Port and prefix.** A free port is leased from `PortRange` (default 5100 to 5199, the range of `voice.yaml`; 5081 to 5095 belong to the CI suite). The lease lasts until the call ends, and a UDP bind probe skips a port some other process holds. The `-out` prefix is `output_<template>_<8 characters of the run id>`, so overlapping calls never share one.
5. **Invocation.** One command, paths relative to `Config.Cwd` (`AutomatedSIP/twoway` for the real tool; the workspace root for the mock):

   ```text
   gotestsum --junitfile <dir>/e2e-report-<name>.xml --ignore-non-json-output-lines --raw-command -- \
     <QA_TWOWAY_BIN> -gotest -listen <bind>:<port> -out <dir>/output_<name>_<id> \
     -dest <route dest> -wav <dir>/in.wav -bucket <bucket> -template <dir>/<name>.json
   ```

   `--ignore-non-json-output-lines` is there because twoway prints `TransactionID: ...` as plain text and gotestsum otherwise stops at the first line that is not a JSON test event. A route that carries headers (`X-ADDI-Tenant`) gets them as SIP URI header parameters on `-dest` (`sip:12345@host:5060?X-ADDI-Tenant=T`), as twoway has no header flag. The exec timeout is `RunSpec.Timeout` (default 480 s).
6. **Read back.** The ids are parsed from stdout and stderr. The JUnit file is parsed into `common.TestResult` (a failure keeps the `Have: ... Expected: ...` text, redacted). For every row of the artifact registry (`compile.Registry`, default `compile.DefaultRegistry()`) the object `<TransactionID><objectSuffix>` is read: from the session for `-bucket disk`, from the store `Deps.Buckets` opens for a GCS name (ADC). A row the registry marks `Required` that is absent is reported in `Missing`; an absent optional row is skipped. `Config.ArtifactWait` can poll for late objects.
7. **Evidence.** `in.wav`, any `output_*` recording twoway wrote, the JUnit file, the redacted stdout and every artifact are saved through `ports.Evidence` under `voice/<out prefix>/`, so two runs of one pass never collide. `Result.Artifacts` maps each source to its evidence key, and `RECORDING` to the recording when there is one.

## Classification

`Result.ClassificationHint` follows `FORGEQA/spec/VOICE-TWOWAY.md`.

| Situation | Hint | `Hints` text |
|---|---|---|
| A required object is missing, `QA` or `SCORE` | `environment` | `route must enable qa_scoring/translation_scoring` |
| Any other required object is missing | `environment` | `<SOURCE> object <tid><suffix> is not in bucket <bucket>` |
| No `TransactionID` in the output (call never connected, SIP failure) | `environment` | `no TransactionID ... did not connect` |
| No JUnit file, or it does not parse | `environment` | `no JUnit report ...` / `driver: parse junit ...` |
| The exec timed out or the backend failed | `environment` | `twoway did not complete: ...` |
| Everything arrived and a native test failed | `product` | none |
| Everything arrived and every test passed | empty | none |

A native test that reads a missing source is never reported as passed, even if twoway's JUnit says so: the mock and a partly loaded template evaluate against what twoway held in memory. Such a test becomes `error` (and is added as `error` if the JUnit file lacks it).

## Route catalog

`Catalog` is the in-memory form of `qa_voice_routes`. `LoadCatalog` seeds it from `voice.yaml`, reading either the spec shape (top-level `routes`, list fields, `enabledIn`, `requiredSecrets`) or the shape of `examples/.forge/qa/voice.yaml` (`e2e.twoway.routes`, `languages: {source, target}`, `ciEnabled`/`localEnabled`, `requiresSecrets`).

`Select(features, languages, env)` returns the cheapest route enabled in `env` that has every feature and every language (`es` matches `es-ES` and `es-MX`): lowest cost class, then fewest surplus features, then name. When none fits it returns a `*NoRouteError` (matches `ports.ErrNoRoute`) whose `Request` is the rendered route request for the ADDI team: a suggested route user (`12345-<features>-<languages>`), the features, the languages and the flags to enable on the test client (`qa_scoring`, `translation_scoring` and the features). A caller turns it into a `route_request` approval and a RISK verdict; the agent never edits `XServer/**`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `driver.New(Deps, Config)`, `Driver.Run(ctx, session, RunSpec) (Result, error)` | Safe for concurrent use. |
| Port | `Driver.ForRun(run)` is a `ports.TwowayDriver` | Maps `common.TwowayRunSpec` onto `RunSpec`; evidence belongs to `run`. An empty route is `ErrInvalid`. |
| Go | `LoadCatalog`, `NewCatalog`, `Catalog.Select`, `Lookup`, `Routes` | |
| Errors | `ErrApprovalRequired` (`*ApprovalRequiredError`), `ports.ErrNoRoute` (`*NoRouteError`), `ErrNoFreePort` | |

`Run` returns an error only when the run cannot be judged at all: bad arguments, an unknown route, a route not enabled here, a costly route without approval, a denied write (`ports.ErrPolicyDenied`), a closed session, a failing evidence store. A missing artifact, a call that never connected and a timeout are results, not errors.

## Data

No tables and no migration: `qa_voice_routes` already exists (`db/migrations/004_full_pipeline.sql`), and the SQL-backed catalog arrives with the worker wiring. Evidence keys are `qa/{tenant}/{project}/{ticket}/pass{N}/voice/<out prefix>/<file>`. Artifact bytes are never logged.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_TWOWAY_BIN` | `./twoway` (resolved against `Config.Cwd`; the skill image sets an absolute path) | worker (voice) | no |
| `QA_TWOWAY_BUCKET` | `disk` | worker (voice) | no |
| `QA_ALLOW_COSTLY_SKILLS` | `false` | worker | no |

`Config` fields without a key (`Cwd`, `DiskDir`, `Env`, `WorkDir`, `SIPHost`, `ListenBind`, `PortMin`/`PortMax`, `Timeout`, `ArtifactWait`) are set by the wiring from the project's `voice.yaml` (`e2e.twoway`).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Route has no `qa_scoring`/`translation_scoring` | `SCORE`/`QA` object is never written; `Missing=[SCORE]`, hint `environment` | `route must enable qa_scoring/translation_scoring`; the route request names the flags |
| All ports of the range are leased | `ErrNoFreePort`, no call | Give each worker its own `PortRange` or lower the concurrency |
| `-bucket` is a GCS name and no opener is wired | `ports.ErrInvalid` before any call is placed | Wire `Deps.Buckets` or use `disk` |
| The call exceeds the timeout | The session ends; result with `environment` and `twoway did not complete` | Raise `Timeout` above twoway's own 480 s STATS wait |
| Sandbox write scope excludes `.qa-voice/` | `ports.ErrPolicyDenied` | Add `.qa-voice/**` to the skill's `writeScope.allow` |

Several worker processes can lease the same port, because the lease is in-process; the UDP probe catches a port that is already bound on the same host, and separate hosts or sandboxes need separate ranges.

## Observability

Two log lines per call, `twoway_call_started` and `twoway_call_finished`, through `pkg/util/log` from the context logger (`service`, `module`, `req_id`, `tenant_id`, `project_id` come from there), with `route`, `port`, `out_prefix`, `exit_code`, `missing` and `classification`. Stdout is redacted before it is stored as evidence. No spans of its own: the sandbox and the stage already own them.

## Run and test locally

```bash
make ci-tools                       # installs gotestsum into GOPATH/bin
go test ./pkg/lib/voice/twoway/driver/...
go test -tags integration ./pkg/lib/voice/twoway/driver/...
```

The default run uses the in-memory fakes. The `integration` tag adds the cases that build `fixtures/qa/voice-mock`, run it as `QA_TWOWAY_BIN` under `gotestsum` in the host sandbox with `-bucket disk`, and check the real JUnit, ids and artifacts (AC-1 to AC-3). The route catalog tests read `FORGEQA/examples/.forge/qa/voice.yaml`, and the template test reads `FORGEQA/examples/twoway/translation-refund-es-en.compiled.json`; both are read-only reference data.

To try the call by hand:

```bash
go build -o /tmp/voice-mock ./fixtures/qa/voice-mock
/tmp/voice-mock -mkwav /tmp/in.wav
gotestsum --junitfile /tmp/e2e.xml --ignore-non-json-output-lines --raw-command -- \
  /tmp/voice-mock -gotest -listen 127.0.0.1:5100 -out /tmp/out/output_x -dest sip:12345@127.0.0.1:5060 \
  -wav /tmp/in.wav -bucket disk -template FORGEQA/examples/twoway/translation-refund-es-en.compiled.json
```
