---
title: Ports, fakes and conformance suites
ticket: P-018
audience: technical
related: [P-003, P-001, P-019]
updated: 2026-10-06
---
# Ports, fakes and conformance suites

`pkg/lib/ports` holds every interface an engine or adapter of FORGE-QA implements: 41 ports, from `Tracker` to `Replay`, plus the `Session` that `Sandbox` returns. It holds interfaces only. Each port has an in-memory fake in `pkg/lib/ports/fakes` and a conformance suite in `pkg/lib/ports/portstest`. The three processes (`qa-api`, `qa-worker`, `qa-poller`) build their `ports.Deps` once at startup in `cmd/<process>/wire.go`. The contract table (methods, owner ticket, fake behaviour, suite) is [`PORTS.md`](../contracts/PORTS.md).

A ticket that needs another area's behaviour depends on the port and tests with the fake. It never waits for, or imports, the implementation. That is what lets most tickets start as soon as the platform core lands.

## How it works

```mermaid
flowchart LR
  subgraph tree [pkg/lib/ports]
    ports[ports: interfaces, Deps, Registry]
    fakes[fakes: one per port]
    suites[portstest: one suite per port]
    wiring[wiring.Build]
  end
  common[pkg/common types] --> ports
  fakes -->|implements| ports
  suites -->|checks| ports
  wiring --> ports
  wiring --> fakes
  impl[implementation ticket] -->|runs| suites
  impl -->|r.Register| wire[cmd/process/wire.go]
  wire --> wiring
  consumer[stage or handler ticket] -->|tests with| fakes
```

The tree imports only the standard library, `pkg/common` and itself. A test (`TestPorts_AC5_importsOnlyCommonAndStdlib`) fails when any file under `pkg/lib/ports` imports something else, so a port can never depend on an implementation.

**Ports.** One file per port, `ctx context.Context` first and `error` last, with godoc on the interface and every method. A test parses `PORTS.md` and fails when a listed port is missing from the package, when a port in the package is not listed, when a method is missing godoc, and when the methods in the table and in the interface differ.

**Errors.** `errors.go` holds the sentinels every port shares (`ErrNotFound`, `ErrInvalid`, `ErrConflict`, `ErrLocked`, `ErrAwaiting`, `ErrPolicyDenied`, `ErrNotQueueable`, and so on). Implementations wrap them with `%w`; callers use `errors.Is`.

**Fakes.** A fake is deterministic: ids come from a counter, time starts at `fakes.Epoch` and moves one second per call, and the same inputs give the same outputs. It is safe for concurrent use and records every call (`Calls`, `CallsTo`) without storing secrets, prompt bodies or artifact bytes. A test can script replies (`OnGetIssue`, `Reply`, `OnExec`, `OnRun`, `Match`) and failures (`FailWith("UpsertComment", err)`). A fake is the reference behaviour: every suite passes against it.

**Suites.** `portstest.TrackerSuite(t, func() ports.Tracker { ... })` runs the cases for one port against a fresh instance per case. A suite uses only the port under test, so it needs no seed data. Suites take a `portstest.T`, which `*testing.T` satisfies; `portstest.NewRecorder()` also satisfies it, which is how `TestPortstest_AC3_trackerSuiteCatchesDuplicateComment` proves that a suite fails against a broken implementation and names the failing case.

```mermaid
sequenceDiagram
  participant T as implementation test
  participant S as portstest.TrackerSuite
  participant I as real tracker
  T->>S: TrackerSuite(t, newTracker)
  loop each case
    S->>I: newTracker()
    S->>I: UpsertComment(key, marker, body) twice
    I-->>S: comment ids
    S->>S: same marker must give one comment
  end
  S-->>T: subtest result per case
```

**Wiring.** `wiring.Build` turns a `ports.Registry` into `ports.Deps`. Each process owns a `registerPorts(r)` function in its `wire.go`; an implementation ticket adds one line there (`r.Register(ports.KindTracker, "jira_cloud", ctor)`) and never edits another ticket's line. For each port kind `Build` chooses an implementation in this order:

```mermaid
flowchart TD
  A[port kind] --> B{QA_PORT_KIND set?}
  B -- "fake and QA_ENV=dev" --> F[fake + port_using_fake warning]
  B -- "a registered name" --> R[that implementation]
  B -- "unknown name" --> E[startup error]
  B -- no --> C{how many registered?}
  C -- one --> R
  C -- several --> E
  C -- none --> D{QA_ENV=dev?}
  D -- yes --> F
  D -- no --> G{required by this process?}
  G -- yes --> E
  G -- no --> N[field stays nil]
```

`Build` collects every problem and returns them in one error, so a misconfigured process is fixed in one pass.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go package | `pkg/lib/ports` | Interfaces, `Deps`, `Kind`, `Registry`, `Register`, sentinel errors. |
| Go package | `pkg/lib/ports/fakes` | `New<Port>()` for every port. |
| Go package | `pkg/lib/ports/portstest` | `<Port>Suite(t, newPort)`; `RendererSuite` also takes the kinds to check; `GitSuite` takes a repo URL. |
| Go package | `pkg/lib/ports/wiring` | `Build(ctx, Options)`. |
| Composition root | `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`, `cmd/qa-poller/wire.go` | `registerPorts`, `buildDeps`, `requiredPorts`. |
| Shared types | `pkg/common/port_types.go` | Request and result structs the ports need that earlier tickets did not define. |

Required ports outside `QA_ENV=dev`:

| Process | Required |
|---|---|
| `qa-api` | Runs, Approvals, Clarify, ManualQueue, ConfigReader, Evidence, Steps, Memory, Library, Skills |
| `qa-worker` | every port except the voice ports (Synthesizer, Mixer, TwowayCompiler, TwowayDriver, VoiceAsserter, Replay), which stay opt-in per project |
| `qa-poller` | Tracker, Scm, Runs, Reentry, ConfigReader, SecretResolver |

`cmd/qa-worker` and `cmd/qa-poller` have no `main.go` yet (tickets W-001 and C-007 add it), so `go build ./...` reports a missing `main` for those two directories until then. `go vet`, `go test` and `make check` are not affected.

## Data

None. Fakes keep their state in memory for the life of the value; nothing is written to disk or to the database.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_ENV` | unset | every process | no |
| `QA_PORT_<KIND>` (for example `QA_PORT_TRACKER`) | unset | every process | no |

`QA_ENV=dev` is the only value that allows fakes. Unset counts as not dev. `QA_PORT_<KIND>` names the registered implementation to use; the value `fake` selects the fake and works only under `QA_ENV=dev`. With no value, one registered implementation is used and several are a startup error. Per-project adapters, such as several trackers, are chosen later by the connector registry, not by `Deps`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A required port has no implementation and `QA_ENV` is not `dev` | The process refuses to start. | One startup error that lists every such port. |
| Two implementations are registered and `QA_PORT_<KIND>` is unset | The process refuses to start. | The error names the port, the registered names and the variable to set. |
| `QA_PORT_<KIND>` names an implementation that is not registered | The process refuses to start. | The error lists the registered names. |
| A constructor returns an error, nil, or a value that is not that port | The process refuses to start. | The error names the port and the implementation. |
| `QA_ENV=dev` and a port has no implementation | A fake fills it. | A warn log `port_using_fake` with `port` and `env`. |
| A suite finds a behaviour the implementation does not match | The implementation's own test fails. | The failing case name, for example `idempotency_upsert_comment_same_marker`. |

## Observability

The only log line this ticket adds is the warning `port_using_fake` (level warn, fields `service`, `module=wire`, `port`, `env`). It is written once per port that a fake fills, at startup. Seeing it in production means `QA_ENV` is wrong. Fakes never log.

## Run and test locally

```bash
go test ./pkg/lib/ports/... ./cmd/qa-worker/... ./cmd/qa-poller/... ./cmd/qa-api/...
go test -race ./pkg/lib/ports/fakes/...
make check
```

Run one port's suite against its fake: `go test ./pkg/lib/ports/fakes -run 'TestFakes_AC2_conformance/Tracker' -v`. Run the same suite against a real implementation by calling `portstest.<Port>Suite` from that implementation's test.

**Adding a method to a port.** An implementation ticket that needs a method the port lacks adds it additively in its own PR, and in the same PR updates the fake, the suite and the table in `PORTS.md`. The AC-1 test fails until all four agree.
