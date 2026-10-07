---
title: twoway driver
ticket: V-005
audience: technical
related: [P-018, K-013, V-001, V-003, V-004, V-007, W-023]
updated: 2026-10-07
---
# twoway driver

`pkg/lib/voice/twoway/driver` places one voice call. It picks a route from the route catalog, copies the WAV and the compiled template into a sandbox session, runs the ADDI `twoway` CLI under `gotestsum` on a free port, waits for it, downloads the artifacts twoway wrote to the bucket and returns the ids, the native results and the evidence. The route decides which behaviour is under test and whether the call costs vendor money, so choosing it and gating it are part of the driver.

## How it works

```mermaid
sequenceDiagram
  participant S as Voice stage
  participant D as Driver
  participant A as Approvals
  participant O as Object store
  participant X as Session (skill-voice)
  participant B as Bucket (disk or GCS)
  S->>D: Select(features, languages, env)
  D-->>S: route, or ErrNoRoute with a route request
  S->>D: Run(session, RunSpec)
  alt costClass high and QA_ALLOW_COSTLY_SKILLS off
    D->>A: Request costly_skill
    D-->>S: ErrApprovalRequired (approval id)
    S->>D: Run again with ApprovalID after approval
  end
  D->>O: Get WAV and template
  D->>X: WriteFile in.wav, template
  D->>X: Exec gotestsum ... -- twoway -gotest -listen bind:port ...
  X-->>D: stdout (ids), exit code
  D->>X: ReadFile junit
  D->>B: download TRANSCRIPT, STATS, QA, SCORE
  D->>O: Put evidence
  D-->>S: TwowayRunResult plus hints
```

**Route catalog.** `Catalog` holds the rows of `qa_voice_routes`: `dest` (the route user), `features`, `languages`, `vendors`, `requiredSecrets`, `enabledIn`, `costClass`, `greetingLeadInMs`, `tenantHeader`. `LoadCatalog` seeds it from the routes of a `voice.yaml` (`e2e.twoway.routes`, or `routes` at the top level). It reads the file shape (`languages: {source, target}`, `vendors: {asr, tts, mt}`, `ciEnabled`, `localEnabled`) and the table shape (lists, `enabledIn`). A route with `ciEnabled: false` and `localEnabled: true` is enabled in `local` only.

**Select.** `Select(features, languages, env)` returns the cheapest route enabled in `env` that offers every feature and language: lowest cost class, then fewest surplus features, then `dest`. It uses the rule of `pkg/lib/voice/scenario` so the scenario writer and the driver choose the same route. A language matches on its primary tag, so `es` matches `es-MX` and `ES_es`. Select returns a route of cost class high; `Run` applies the cost rule. When no route fits, the error is a `*NoRouteError` that wraps `ports.ErrNoRoute` and carries a `RouteRequest`: a suggested route user (`12345-translation-es`), the features, the languages, the environment and a rendered text for the dev team. `XServer/**` is production code of the ADDI repository; the agent never edits it.

**Cost gate.** A route of cost class high runs when `QA_ALLOW_COSTLY_SKILLS` is true. Otherwise `Run` opens a `costly_skill` approval (subject = route `dest`) and returns `*ApprovalRequiredError`, which wraps `ErrApprovalRequired` and names the approval. After a person approves it, call `Run` again with `RunSpec.ApprovalID`. A pending, rejected or expired approval returns the same error; an approval of another kind or for another route is `ports.ErrInvalid`. Nothing runs before the gate passes.

**Run.** In order:

1. Read the WAV and the template from the object store (`WavKey`, `TemplateKey`). The template name decides the file names.
2. Write both into `qa-voice/<run id>/` of the session. The run id is unique per call, so concurrent calls never write the same file.
3. Take a port from the pool (`voice.portRange`, default 5100-5199). The pool reserves the port until the call ends and probes UDP and TCP, so a port another process holds is skipped.
4. Execute, with `Cwd` as the working directory (`AutomatedSIP/twoway` for the ADDI checkout, empty for the mock):

   ```text
   gotestsum --format standard-verbose --junitfile <dir>/e2e-report-<name>.xml --raw-command --
     <twoway> -gotest -listen <bind>:<port> -out <dir>/output_<name> -dest <sip uri>
     -wav <dir>/in.wav -bucket <disk|gcs-bucket> -template <dir>/<name>.json
   ```

5. Parse `TransactionID`, `ServerCID` and `ClientCID` from the output.
6. Read the JUnit file into native results. The `Have:` and `Expected:` lines of a failing test go to `RunResult.Native`.
7. Download `<transaction id><objectSuffix>` for every artifact of the registry (`compile.DefaultRegistry`: TRANSCRIPT `.json`, STATS `_stats.json`, QA `_qa.json`, SCORE `_score.json`). Bucket `disk` reads them from the session (`DiskBucketDir`, default the call folder, which is where the voice-mock writes them; the ADDI twoway uses `data/buckets`). A GCS name reads them from `Deps.Bucket`, an object store with Application Default Credentials.
8. Store the evidence under `<OutPrefix>/<run id>/`: `in.wav`, `stdout.txt`, the JUnit file, the recording files twoway wrote under the `-out` prefix and each artifact object. `Artifacts[source]` is the evidence key.

**Classification.** A required artifact that never arrived, or a call that printed no ids, is a result, not an error: `Missing` lists the sources, `ClassificationHint` is `environment` and `Hints` says why. A missing QA or SCORE object gets the hint `route must enable qa_scoring/translation_scoring`. A native test that reads a missing source is never reported as passed: it becomes `error`. A native test that fails with all artifacts present has no hint, so the verdict stage classifies it as a product failure.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `New(Deps, Config, ...Option) (*Driver, error)` | `Deps.Store` is required. `WithPortPool`, `WithRunIDs` for tests. |
| Go | `(*Driver).Run(ctx, ports.Session, RunSpec) (RunResult, error)` | `RunResult` embeds `common.TwowayRunResult` and adds `Hints`, `Native`, `Evidence`, `Argv`, `ExitCode`. |
| Go | `LoadCatalog(io.Reader)`, `NewCatalog(...Route)`, `(*Catalog).Select/Lookup/Routes` | `Route` embeds `scenario.Route` and adds `TenantHeader`. |
| Go | `ParseJUnit([]byte) ([]common.TestResult, []NativeDetail, error)` | Handles `<testsuites>` and `<testsuite>` roots and nested suites. |
| Go | `NewPort(*Driver, *Catalog)` | Implements `ports.TwowayDriver`; the port route is a catalog `dest`. An empty route is `ErrInvalid`, an unknown one `ErrNotFound`. |
| Go | `PortPool.Acquire(bind, [lo, hi]) (port, release, error)` | `ports.ErrConflict` when the range is exhausted. |
| Errors | `ErrApprovalRequired`, `*ApprovalRequiredError`, `*NoRouteError` | Use `errors.Is` and `errors.As`. |

`RunSpec` fields: `Route`, `WavKey`, `TemplateKey`, `Bucket`, `ListenBind`, `PortRange`, `OutPrefix` (default `voice`), `Timeout` (default 480 s), `RunID`, `ProjectID`, `ApprovalID`. A zero value takes the `Config` default.

## Data

No tables of its own. It reads rows of `qa_voice_routes` (through `NewCatalog`) and writes evidence objects. The SIP destination is `sip:<dest>@127.0.0.1:5060` (`Config.DestTemplate`) unless `dest` already starts with `sip:`. A route with a `tenantHeader` gets it as a SIP URI header: `?X-ADDI-Tenant=<value>`.

## Configuration

| Key | Default | Meaning |
|---|---|---|
| `QA_TWOWAY_BIN` | `./twoway` | The twoway executable. The `skill-voice` image sets it to `/usr/local/bin/twoway`. |
| `QA_TWOWAY_BUCKET` | `disk` | A GCS bucket name or exactly `disk`. |
| `QA_ALLOW_COSTLY_SKILLS` | `false` | Lets a route of cost class high run without an approval. |

`ConfigFromEnv(getenv)` reads these three. The other settings are `Config` fields set by the worker from `voice.yaml`: `Cwd`, `ListenBind` (127.0.0.1), `PortRange` (5100-5199; 5081-5095 belong to the CI suite), `Timeout` (480 s, the STATS wait of twoway), `DestTemplate`, `DiskBucketDir`, `Env` (`ci`, `local` or `staging`; a route not enabled there is `ErrInvalid`) and `ProjectID`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| No route offers the features and languages | `Select` returns `*NoRouteError` | The rendered route request: suggested route user, features, languages |
| Costly route without approval | `Run` returns `ErrApprovalRequired` and opens a `costly_skill` approval | The approval in the inbox; nothing was run |
| WAV or template not in the store | `ports.ErrNotFound` | The error names the key |
| Template is not JSON | `ports.ErrInvalid` | The error names the key |
| Route not enabled in `Config.Env`, bucket is a GCS name and `Deps.Bucket` is nil, bad port range | `ports.ErrInvalid` | The error names the cause |
| No free port in the range | `ports.ErrConflict` | The error names the range |
| The session fails (closed, policy denied) | The session error, wrapped | The error names the route |
| twoway printed no ids | Result with every required source in `Missing`, hint `no callback` | `environment` classification |
| gotestsum wrote no JUnit file | Result without native results, hint `no junit report` | Same, with the exit code |
| QA or SCORE object not in the bucket | `Missing`, hint `route must enable qa_scoring/translation_scoring`, tests reading it become `error` | `environment` classification |
| A native test fails, all artifacts present | Native result `fail` with Have and Expected | No hint |
| Recordings cannot be collected | A hint; the call result is kept | `recordings not collected: ...` |

## Observability

The driver logs nothing and starts no spans. It never writes secret values, tokens or artifact bytes to a log. Everything a person needs is in the result and the evidence: the argv (`RunResult.Argv`), the exit code, the hints, the stdout and the JUnit file. The voice stage records them on the run.

## Run and test locally

```bash
go test ./pkg/lib/voice/twoway/driver/...                        # unit tests with fakes
go install gotest.tools/gotestsum@v1.12.0                          # or: make ci-tools
go test -tags integration ./pkg/lib/voice/twoway/driver/...      # real gotestsum against fixtures/qa/voice-mock
```

The integration tests build `fixtures/qa/voice-mock` and a small wrapper (`testdata/twowaywrap`). The wrapper turns the plain lines the mock prints into test2json events, because `gotestsum --raw-command` accepts only JSON; the real twoway with `-gotest` does that itself. Setting `TWOWAY_OMIT=_score.json` makes the wrapper delete the SCORE object, which models a route without `translation_scoring`.

Use the driver in a worker:

```go
cfg := driver.ConfigFromEnv(os.Getenv)
d, _ := driver.New(driver.Deps{Store: objects, Bucket: gcs, Approvals: approvals}, cfg)
route, err := catalog.Select([]string{"translation"}, []string{"es"}, "ci")
res, err := d.Run(ctx, session, driver.RunSpec{Route: route, WavKey: wav, TemplateKey: tpl})
```

Related: [WAV authoring](wav-authoring-twoway.md), [template compiler](twoway-template-compiler-linter-extensible.md), [voice replay](voice-replay.md).
