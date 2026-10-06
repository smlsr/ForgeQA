import {
  RunDetailSchema,
  StageResultSchema,
  getRunsByIdApplicabilityResponse,
  getRunsByIdBriefResponse,
  getRunsByIdBundleResponse,
  getRunsByIdDiffResponse,
  getRunsByIdLedgerResponse,
  getRunsByIdObservationsResponse,
  getRunsByIdPlanResponse,
  getRunsByIdRecordingsResponse,
  getRunsByIdStagesResponse,
  getRunsByIdVerdictResponse,
  getRunsResponse,
  postRunsByIdCancelResponse,
  postRunsByIdPlanBody,
  postRunsByIdPlanResponse,
  postRunsByIdResumeBody,
  postRunsByIdResumeResponse,
  putRunsByIdApplicabilityBody,
  putRunsByIdApplicabilityResponse,
  startRunBody,
  startRunResponse,
} from "@forge-qa/contracts/runs";
import { getStrategiesSelectionsResponse } from "@forge-qa/contracts/strategies";
import { useSSE } from "@forge-qa/platform/react";
import { error as reportError } from "@forge-qa/platform/telemetry";
import { useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { z } from "zod";
import {
  dashboardKeys,
  decode,
  getQuery,
  pagedQuery,
  seg,
  useApiMutation,
  useScope,
  withCursor,
  type ById,
  type Key,
  type Scope,
} from "./dashboard";
import { queueKeys } from "./queue";

export interface RunsFilter {
  status?: string;
  ticketRef?: string;
  limit?: number;
}

export const runsKeys = {
  all: (project: string) => [project, "runs"] as const,
  list: (project: string, filter: RunsFilter = {}) => [project, "runs", "list", filter] as const,
  paged: (project: string, filter: RunsFilter = {}) => [project, "runs", "paged", filter] as const,
  detail: (project: string, id: string) => [project, "runs", "detail", id] as const,
  stages: (project: string, id: string) => [project, "runs", "stages", id] as const,
  verdict: (project: string, id: string) => [project, "runs", "verdict", id] as const,
  diff: (project: string, id: string) => [project, "runs", "diff", id] as const,
  ledger: (project: string, id: string) => [project, "runs", "ledger", id] as const,
  brief: (project: string, id: string) => [project, "runs", "brief", id] as const,
  bundle: (project: string, id: string) => [project, "runs", "bundle", id] as const,
  applicability: (project: string, id: string) => [project, "runs", "applicability", id] as const,
  plan: (project: string, id: string) => [project, "runs", "plan", id] as const,
  recordings: (project: string, id: string) => [project, "runs", "recordings", id] as const,
  observations: (project: string, id: string) => [project, "runs", "observations", id] as const,
  selections: (project: string, id: string) => [project, "runs", "selections", id] as const,
};

const RunsPage = withCursor(getRunsResponse);

const runPath = (id: string, tail = "") => `/v1/runs/${seg(id)}${tail}`;

/** URL path of one file of a run bundle. A redirect to a signed URL, so pages link to it rather than fetch it. */
export const runBundleFilePath = (id: string, file: string) => runPath(id, `/bundle/${seg(file)}`);
/** URL path of the zip of a whole run bundle. */
export const runExportPath = (id: string) => runPath(id, "/export");

export const runsQueries = {
  list: (scope: Scope, filter: RunsFilter = {}) =>
    getQuery(scope, runsKeys.list(scope.project, filter), {
      path: "/v1/runs",
      schema: RunsPage,
      query: { ...filter },
    }),
  infinite: (scope: Scope, filter: RunsFilter = {}) =>
    pagedQuery(scope, runsKeys.paged(scope.project, filter), {
      path: "/v1/runs",
      schema: RunsPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.detail(scope.project, id), { path: runPath(id), schema: RunDetailSchema }),
  stages: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.stages(scope.project, id), {
      path: runPath(id, "/stages"),
      schema: getRunsByIdStagesResponse,
    }),
  verdict: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.verdict(scope.project, id), {
      path: runPath(id, "/verdict"),
      schema: getRunsByIdVerdictResponse,
    }),
  diff: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.diff(scope.project, id), { path: runPath(id, "/diff"), schema: getRunsByIdDiffResponse }),
  ledger: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.ledger(scope.project, id), {
      path: runPath(id, "/ledger"),
      schema: getRunsByIdLedgerResponse,
    }),
  brief: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.brief(scope.project, id), { path: runPath(id, "/brief"), schema: getRunsByIdBriefResponse }),
  bundle: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.bundle(scope.project, id), {
      path: runPath(id, "/bundle"),
      schema: getRunsByIdBundleResponse,
    }),
  applicability: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.applicability(scope.project, id), {
      path: runPath(id, "/applicability"),
      schema: getRunsByIdApplicabilityResponse,
    }),
  plan: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.plan(scope.project, id), { path: runPath(id, "/plan"), schema: getRunsByIdPlanResponse }),
  recordings: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.recordings(scope.project, id), {
      path: runPath(id, "/recordings"),
      schema: getRunsByIdRecordingsResponse,
    }),
  observations: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.observations(scope.project, id), {
      path: runPath(id, "/observations"),
      schema: getRunsByIdObservationsResponse,
    }),
  selections: (scope: Scope, id: string) =>
    getQuery(scope, runsKeys.selections(scope.project, id), {
      path: "/v1/strategies/selections",
      schema: getStrategiesSelectionsResponse,
      query: { runId: id },
    }),
};

export const useRuns = (filter?: RunsFilter) => useQuery(runsQueries.list(useScope(), filter));
export const useRun = (id: string) => useQuery(runsQueries.detail(useScope(), id));
export const useRunStages = (id: string) => useQuery(runsQueries.stages(useScope(), id));
export const useRunVerdict = (id: string) => useQuery(runsQueries.verdict(useScope(), id));
export const useRunDiff = (id: string) => useQuery(runsQueries.diff(useScope(), id));
export const useRunLedger = (id: string) => useQuery(runsQueries.ledger(useScope(), id));
export const useRunBrief = (id: string) => useQuery(runsQueries.brief(useScope(), id));
export const useRunBundle = (id: string) => useQuery(runsQueries.bundle(useScope(), id));
export const useRunApplicability = (id: string) => useQuery(runsQueries.applicability(useScope(), id));
export const useRunPlan = (id: string) => useQuery(runsQueries.plan(useScope(), id));
export const useRunRecordings = (id: string) => useQuery(runsQueries.recordings(useScope(), id));
export const useRunObservations = (id: string) => useQuery(runsQueries.observations(useScope(), id));
export const useRunSelections = (id: string) => useQuery(runsQueries.selections(useScope(), id));

/** Starts a run. Sends an Idempotency-Key, so a double click starts one run. */
export const useStartRun = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/runs",
    body: (vars: z.input<typeof startRunBody>) => vars,
    request: startRunBody,
    response: startRunResponse,
    idempotent: true,
    invalidate: (project) => [runsKeys.all(project), dashboardKeys.all(project), queueKeys.all(project)],
  });

export const useResumeRun = () =>
  useApiMutation({
    method: "POST",
    path: (vars: ById<z.input<typeof postRunsByIdResumeBody>>) => runPath(vars.id, "/resume"),
    body: (vars) => vars.body,
    request: postRunsByIdResumeBody,
    response: postRunsByIdResumeResponse,
    invalidate: (project, vars) => [
      runsKeys.detail(project, vars.id),
      runsKeys.list(project),
      dashboardKeys.summary(project),
      queueKeys.all(project),
    ],
  });

export const useCancelRun = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => runPath(vars.id, "/cancel"),
    response: postRunsByIdCancelResponse,
    invalidate: (project, vars) => [
      runsKeys.detail(project, vars.id),
      runsKeys.list(project),
      dashboardKeys.summary(project),
      queueKeys.all(project),
    ],
  });

/** Approve or send back the plan of a run that waits on plan review. */
export const useDecideRunPlan = () =>
  useApiMutation({
    method: "POST",
    path: (vars: ById<z.input<typeof postRunsByIdPlanBody>>) => runPath(vars.id, "/plan"),
    body: (vars) => vars.body,
    request: postRunsByIdPlanBody,
    response: postRunsByIdPlanResponse,
    invalidate: (project, vars) => [
      runsKeys.plan(project, vars.id),
      runsKeys.detail(project, vars.id),
      runsKeys.list(project),
      dashboardKeys.summary(project),
    ],
  });

/** Human override of the applicability decision of one test kind. */
export const useOverrideApplicability = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: ById<z.input<typeof putRunsByIdApplicabilityBody>>) => runPath(vars.id, "/applicability"),
    body: (vars) => vars.body,
    request: putRunsByIdApplicabilityBody,
    response: putRunsByIdApplicabilityResponse,
    invalidate: (project, vars) => [
      runsKeys.applicability(project, vars.id),
      runsKeys.plan(project, vars.id),
      runsKeys.detail(project, vars.id),
    ],
  });

const RunEventSchema = z.looseObject({ runId: z.string() });

const StageCompletedSchema = z.object({
  runId: z.string(),
  stage: z.string(),
  status: StageResultSchema.shape.status,
  costUsdMicros: StageResultSchema.shape.costUsdMicros.optional(),
});

const RunFinishedSchema = z.object({ runId: z.string(), overall: z.string() });

export type StageCompleted = z.infer<typeof StageCompletedSchema>;

interface StageListLike {
  items?: unknown;
}

function stageRows(cache: unknown): { rows: Record<string, unknown>[]; wrap: (rows: unknown[]) => unknown } | undefined {
  if (Array.isArray(cache)) return { rows: cache as Record<string, unknown>[], wrap: (rows) => rows };
  const items = (cache as StageListLike | undefined)?.items;
  if (Array.isArray(items)) {
    return { rows: items as Record<string, unknown>[], wrap: (rows) => ({ ...(cache as object), items: rows }) };
  }
  return undefined;
}

/**
 * Applies one `stage.completed` event to a cached stage list: the row of that stage changes status
 * and cost, or is appended when the stage has no row yet. Returns the input when it is not a list.
 */
export function applyStageCompleted(cache: unknown, event: StageCompleted): unknown {
  const list = stageRows(cache);
  if (list === undefined) return cache;
  const patch: Record<string, unknown> = { status: event.status };
  if (event.costUsdMicros !== undefined) patch["costUsdMicros"] = event.costUsdMicros;
  const known = list.rows.some((row) => row["stage"] === event.stage);
  if (known) return list.wrap(list.rows.map((row) => (row["stage"] === event.stage ? { ...row, ...patch } : row)));
  return list.wrap([
    ...list.rows,
    {
      id: `${event.runId}-${event.stage}`,
      runId: event.runId,
      stage: event.stage,
      output: null,
      costUsdMicros: 0,
      startedAt: null,
      endedAt: null,
      ...patch,
    },
  ]);
}

function parseData<S extends z.ZodType>(schema: S, data: unknown, path: string): z.output<S> | undefined {
  try {
    return decode(schema, data, { method: "GET", path });
  } catch {
    // decode already reported the mismatch to telemetry; one bad event must not stop the stream.
    return undefined;
  }
}

/** Routes one run event to the caches it changes. `stage.completed` writes in place and never refetches. */
export function applyRunEvent(
  client: QueryClient,
  project: string,
  runId: string,
  type: string,
  data: unknown,
): void {
  const path = runPath(runId, "/events");
  if (type === "com.forgeqa.stage.completed") {
    const event = parseData(StageCompletedSchema, data, path);
    if (event === undefined) return;
    const key = runsKeys.stages(project, runId);
    const state = client.getQueryState(key);
    // A load that is still in flight may carry data older than this event, and a query with no data
    // has nothing to patch: both refetch once. Loaded data is patched in place.
    if (state?.data === undefined || state.fetchStatus === "fetching") void client.invalidateQueries({ queryKey: key });
    if (state?.data !== undefined) {
      client.setQueryData(key, (old: unknown) => (old === undefined ? old : applyStageCompleted(old, event)));
    }
    return;
  }
  if (type === "com.forgeqa.run.finished" || type === "com.forgeqa.run.kicked_back") {
    const finished = type === "com.forgeqa.run.finished" ? parseData(RunFinishedSchema, data, path) : undefined;
    const overall = finished?.overall ?? "kicked_back";
    client.setQueryData(runsKeys.detail(project, runId), (old: unknown) =>
      old === undefined || old === null ? old : { ...(old as object), overall },
    );
    const keys: Key[] = [runsKeys.detail(project, runId), runsKeys.list(project), dashboardKeys.summary(project)];
    if (finished !== undefined) {
      keys.push(
        runsKeys.verdict(project, runId),
        runsKeys.diff(project, runId),
        runsKeys.ledger(project, runId),
        runsKeys.bundle(project, runId),
      );
    }
    for (const queryKey of keys) void client.invalidateQueries({ queryKey });
    return;
  }
  if (type === "com.forgeqa.run.awaiting" || type === "com.forgeqa.run.resumed") {
    for (const queryKey of [
      runsKeys.detail(project, runId),
      runsKeys.plan(project, runId),
      dashboardKeys.summary(project),
    ]) {
      void client.invalidateQueries({ queryKey });
    }
  }
}

/**
 * Live events of one run (`GET /v1/runs/{id}/events`). Stage results land in `runsKeys.stages`
 * in place; run start, finish and kick-back refresh the detail, verdict and counters.
 */
export function useRunEvents(runId: string) {
  const scope = useScope();
  const client = useQueryClient();
  return useSSE({
    path: runPath(runId, "/events"),
    schema: RunEventSchema,
    enabled: scope.ready,
    onEvent: (event) => {
      try {
        applyRunEvent(client, scope.project, runId, event.type, event.data);
      } catch (thrown) {
        reportError(thrown, { "http.route": "/v1/runs/{id}/events" });
      }
    },
  });
}
