---
title: Console api layer
ticket: U-017
audience: technical
related: [U-016, U-018, U-019, U-001, U-002, U-003, U-004, U-005, U-006, U-007, U-008, U-009, U-010, U-011, U-012, U-013, U-014]
updated: 2026-10-06
---
# Console api layer

`apps/web/console/src/api/<resource>.ts` is the only place the console talks to `/v1/*`. One file per API resource exports a key factory, `queryOptions` builders, query hooks and mutation hooks. Screens never build a URL, a query key or an invalidation list; two screens that show the same resource therefore always share one cache entry. The files read the HTTP client with `useHttp()` and the project with `useSession()` from `@forge-qa/platform/react`, so they run before the app shell exists and never import app files.

`projects.ts` and `skills.ts` are written by U-001, because the shell needs them first.

## How it works

```mermaid
sequenceDiagram
  participant S as screen
  participant H as hook (useRun)
  participant Q as TanStack Query
  participant C as HTTP client
  participant A as qa-api
  S->>H: useRun("run-1")
  H->>Q: queryOptions(key = [project, "runs", "detail", "run-1"])
  Q->>C: GET /v1/runs/run-1 (Bearer, X-Forge-Project)
  C->>A: request
  A-->>C: JSON
  C-->>Q: raw value
  Q->>Q: parse with @forge-qa/contracts
  alt matches the contract
    Q-->>S: typed data
  else mismatch
    Q-->>S: ContractError (kind "Contract", issues[].path)
    Q->>Q: telemetry.error once, no retry
  end
```

### Keys

Every key is an array that starts with the project id and then the resource name: `[projectId, "runs", "stages", "run-1"]`. The factory takes the project as its first argument:

```ts
runsKeys.stages(project, "run-1");   // [project, "runs", "stages", "run-1"]
runsKeys.all(project);               // prefix of every runs key of that project
manualKeys.inbox(project);           // prefix of every inbox filter
```

Two projects can never share an entry, so a project switch needs no manual cache clearing for correctness (the shell still clears caches on sign-out). Hooks take the project from the session; `useScope()` returns it with the HTTP client. While no project is selected the query builders are disabled and send nothing.

List filters are the last key element (`{ state: "pending" }`). An empty filter in an invalidation key matches every filter, so `manualKeys.inbox(project)` refreshes all inbox variants.

### Queries

Each file exports `<resource>Queries.<name>(scope, ...args)` builders that return `queryOptions`. Use them in a hook, a route loader (`queryClient.ensureQueryData(...)`) or a prefetch. The hooks are one-liners over the builders:

```ts
const run = useRun(id);                    // runsQueries.detail
const inbox = useManualInbox({ state: "pending" });
```

- Every answer is parsed with the schema from `@forge-qa/contracts`. A mismatch ends in a `ContractError` (`kind: "Contract"`, the request `method` and `path`, and `issues[]` with every offending path). It is reported to telemetry once and never retried, and no page receives unparsed data.
- A transport failure ends in the platform `ApiError` (`kind` is `Unauthorized`, `NotFound`, `Forbidden`, `Network` and so on). A dropped connection or a 5xx is retried once; a 4xx is final.
- Lists return `{ items, nextCursor }`. The generated list schemas name only `items`, so list builders wrap them with `withCursor` and keep `nextCursor`. Pass `{ cursor }` as a filter to ask for the next page, or use `runsQueries.infinite` (`useInfiniteQuery`) for the runs list.

### Mutations

A mutation hook is a `useMutation` that sends one request and then invalidates a fixed list of keys. The list is part of the hook, not of the screen:

| Hook | Invalidates |
|---|---|
| `useSubmitReview` (manual) | `manualKeys.inbox`, `manualKeys.review(id)`, `dashboardKeys.summary`, `queueKeys.all` |
| `useStartRun` (runs) | `runsKeys.all`, `dashboardKeys.all`, `queueKeys.all` |
| `useSaveConfig` (config) | `configKeys.kind(kind)`, `configKeys.overview`, `configKeys.revisions` |

`mutateAsync` resolves after the active queries have refetched. The body is parsed with the contract's body schema before it is sent; a body that breaks it is never sent and ends in a `ContractError`. Every call that creates something (runs, queue items, tickets, proposals, comments, scenarios, keys) sends a fresh `Idempotency-Key`. The OpenAPI files do not mark the operations, so the rule of CURSOR_PREAMBLE applies: every create POST sends one.

Secrets: `useCreateSecret` sends the value and `useSecrets` returns names only. `useCreateApiKey` returns the key secret in the mutation result; do not copy it into a cache or a log.

### Live run events

`useRunEvents(runId)` subscribes to `GET /v1/runs/{id}/events` with `useSSE` from `@forge-qa/platform/react` and routes each event to the caches it changes.

```mermaid
flowchart TD
  ev["event from the stream"] --> t{type}
  t -->|"stage.completed"| loaded{"stages cached<br/>and not loading?"}
  loaded -->|yes| patch["setQueryData runsKeys.stages<br/>(status and cost of that stage)"]
  loaded -->|no| refetch["invalidate runsKeys.stages once"]
  t -->|"run.finished / run.kicked_back"| fin["patch runsKeys.detail overall<br/>invalidate detail, list, verdict, diff, ledger, bundle, dashboard"]
  t -->|"run.awaiting / run.resumed"| aw["invalidate detail, plan, dashboard"]
```

`stage.completed` never refetches loaded data: the row of that stage is replaced in place, or appended when the stage has no row yet. An event that breaks its schema is reported once and ignored; the stream keeps going.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Plumbing | `dashboard.ts` | `useScope`, `getQuery`, `pagedQuery`, `useApiMutation`, `useDeleteMutation`, `decode`, `withCursor`, `invalidateAll`, `ContractFailure`, `Failure`. Imported by every other api file; it imports none. |
| Resource files | see below | Each exports `<resource>Keys`, `<resource>Queries` and hooks. |

| File | Hooks |
|---|---|
| `api-keys.ts` | `useApiKeys`, `useCreateApiKey`, `useRevokeApiKey` |
| `approvals.ts` | `useApprovals`, `useDecideApproval` |
| `areas.ts` | `useAreas`, `useCreateArea`, `useUpdateArea`, `useDeleteArea` |
| `artifacts.ts` | `useRunArtifacts` |
| `audit.ts` | `useAudit` |
| `clarifications.ts` | `useClarifications`, `useAnswerClarification` |
| `config.ts` | `useConfigOverview`, `useConfigKind`, `useConfigRevisions`, `useApplicability`, `useSaveConfig`, `useRollbackConfig`, `useSyncConfig`, `useSaveApplicability` |
| `connectors.ts` | `useConnectors`, `useCreateConnector`, `useUpdateConnector`, `useDeleteConnector`, `useProbeConnector` |
| `dashboard.ts` | `useDashboard` |
| `datasets.ts` | `useDatasets`, `useDataset`, `useCreateDataset` |
| `environments.ts` | `useEnvironments`, `useCreateEnvironment`, `useProbeEnvironment` |
| `inventory.ts` | `useInventory`, `useRebuildInventory`, `useSaveAcMap` |
| `library.ts` | `useLibrary`, `useLibraryAsset`, `useLibraryVersions`, `useVerifiers`, `useApproveLibraryAsset`, `useSearchLibrary`, `useCreateVerifier`, `useApproveVerifier` |
| `manual.ts` | `useManualInbox`, `useManualReview`, `useManualEvidence`, `useManualEvidenceItem`, `useStartManualReview`, `useSaveMarks`, `useSubmitReview`, `useAcceptManualItem`, `useRejectManualItem`, `useDeleteEvidence` |
| `memory.ts` | `useMemory`, `useMemoryEntries`, `useMemoryRender`, `useWriteMemory`, `useCreateMemoryEntry`, `useUpdateMemoryEntry`, `useDeleteMemoryEntry`, `useConfirmMemoryEntry`, `useImportMemory`, `useSyncMemory` |
| `models.ts` | `useModelRoutes`, `useSaveModelRoutes`, `useProbeModel` |
| `notifications.ts` | `useNotifications`, `useCreateNotification`, `useUpdateNotification`, `useDeleteNotification`, `useTestNotification` |
| `outputs.ts` | `useRunOutput` |
| `queue.ts` | `useWorkQueue` |
| `regression.ts` | `useRegressionPlans`, `useRegressionPlan`, `useCreateRegressionPlan`, `useUpdateRegressionPlan`, `useDeleteRegressionPlan`, `useRunRegressionPlan` |
| `repo.ts` | `useRepoTree`, `useProposeRepoChange` |
| `reports.ts` | `useReportLedger`, `useMonthlyReport`, `useChangelog` |
| `runs.ts` | `useRuns`, `useRun`, `useRunStages`, `useRunVerdict`, `useRunDiff`, `useRunLedger`, `useRunBrief`, `useRunBundle`, `useRunApplicability`, `useRunPlan`, `useRunRecordings`, `useRunObservations`, `useRunSelections`, `useStartRun`, `useResumeRun`, `useCancelRun`, `useDecideRunPlan`, `useOverrideApplicability` |
| `schedules.ts` | `useSchedules`, `useCreateSchedule`, `useUpdateSchedule`, `useDeleteSchedule` |
| `scout.ts` | `useScoutResult`, `useStartScout`, `useApplyScout` |
| `secrets.ts` | `useSecrets`, `useCreateSecret`, `useDeleteSecret` |
| `setup.ts` | `useSetupState`, `useVerifySetup`, `useScanSetup` |
| `steps.ts` | `useStepSets`, `useStepSet`, `useStepComments`, `useSaveStepRevision`, `useAddStepComment`, `useReworkSteps`, `useAcceptSteps`, `useRejectSteps` |
| `strategies.ts` | `useStrategies`, `useStrategy`, `useStrategyVersions`, `useStrategyProposals`, `useStrategyProposal`, `useCreateStrategy`, `useSaveStrategy`, `useDeleteStrategy`, `useCreateStrategyProposal`, `useDecideStrategyProposal` |
| `tenants.ts` | `useTenants`, `useCreateTenant` |
| `tickets.ts` | `useTickets`, `useTicket`, `useTicketGate`, `useCreateTicket`, `useUpdateTicket`, `useLinkJira` |
| `voice.ts` | `useVoiceScenarios`, `useVoiceScenario`, `useVoiceReplay`, `useVoiceRoutes`, `useVoiceArtifactSources`, `useCreateVoiceScenario`, `useUpdateVoiceScenario`, `useDeleteVoiceScenario`, `useCompileVoiceScenario`, `useRunVoiceScenario`, `usePromoteVoiceScenario`, `useCreateVoiceRoute`, `useUpdateVoiceRoute`, `useCreateVoiceArtifactSource`, `useRequestVoiceRoute` |

Path helpers instead of hooks, for routes that answer a file: `runBundleFilePath`, `runExportPath`, `artifactPath`, `datasetDownloadPath`, `reportExportPath`. A page links to them or hands them to a download component.

## Data

No persistence. Query data lives in the TanStack Query cache under the keys above. Contract schemas come from `@forge-qa/contracts/<resource>`; many operations are still `any` in OpenAPI, so for those the parse only proves the JSON envelope. When the spec gains a schema, regeneration tightens the check with no change here.

## Configuration

None. The HTTP client, base URL and session are provided by the app shell (U-001).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Response breaks the contract | Query ends in `ContractError`, one `telemetry.error`, no retry | Page error state; a trace event naming the route (never the body) |
| 401 | Platform client calls `onUnauthorized`; the shell signs out | Login page |
| 403 / 404 | `ApiError` kind `Forbidden` / `NotFound`; not retried | Forbidden state / "not found in this project" |
| 5xx or network drop | One retry, then `ApiError` | Page error state with retry |
| Event stream drops | `useSSE` reconnects with `Last-Event-ID`; stage rows resume | Stream status becomes `reconnecting` |
| No project selected | Queries stay disabled, nothing is sent | Project picker of the shell |

## Observability

`telemetry.error` is called with an `Error` named `ContractError` and the attributes `http.request.method` and `http.route` (the route template, for example `/v1/runs/:id`). Messages are redacted by the telemetry wrapper. Bearer tokens, secret values and e-mail addresses are never logged.

## Not covered by the contracts

- Repository file, blame, pull request and search endpoints, and a trends endpoint, are not in `api/openapi`; there is no hook for them. Reports trends are read from `useReportLedger`.
- Evidence upload (`POST /v1/queue/manual/{id}/evidence`) is `multipart/form-data`. `@forge-qa/platform/http` sends JSON only, so there is no upload hook; list, read and delete are there. U-003 needs a multipart method on the platform client first.
- Bundle files, exports, artifacts, dataset downloads and report exports are files, not JSON; they have path helpers only.
- Webhook intake (`/intake/*`), `/v1/projects/*` (U-001) and `/v1/skills/*` (U-001) are out of scope.

## Run and test locally

```bash
pnpm --filter @forge-qa/console test -- api
pnpm --filter @forge-qa/console lint typecheck
```

Each `src/api/<resource>.test.tsx` renders the hooks with `renderApi` from `src/api/test/harness.tsx` (auth session, `HttpClientProvider`, `QueryClientProvider`) against `setupMsw()` from `@forge-qa/testing/msw`. Operations the shared handlers do not serve yet are stubbed in the test with `msw.server.use`. `expectProjectScoped` checks that every key factory starts with the project id. `runMutation` spies on `invalidateQueries` and returns the keys it was called with.
