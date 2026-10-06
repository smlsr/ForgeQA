import type { Json, Seed } from "../seed";
import { at, clone, STAGE_IDS, type Row, type StageId } from "./common";

export interface StageRow {
  id: string;
  runId: string;
  stage: string;
  status: "ok" | "fail" | "skipped" | "kicked_back" | "awaiting";
  output: unknown;
  costUsdMicros: number;
  startedAt: string;
  endedAt: string;
}

export type RunRow = Row & {
  ticketRef: string;
  pass: number;
  status: string;
  mode: string;
  overall: string;
  cases: Json[];
  stages: StageRow[];
};

export interface StageOptions {
  /** Stage that ends `fail`; later stages are `skipped`. */
  failAt?: StageId;
  /** Last stage that ran; later stages are left out. */
  until?: StageId;
}

/** One StageResult per pipeline stage: `ok` unless `failAt` or `until` says otherwise. */
export function buildStageResults(runId: string, options: StageOptions = {}): StageRow[] {
  const last = options.until === undefined ? STAGE_IDS.length - 1 : STAGE_IDS.indexOf(options.until);
  const failed = options.failAt === undefined ? -1 : STAGE_IDS.indexOf(options.failAt);
  return STAGE_IDS.slice(0, last + 1).map((stage, index) => ({
    id: `${runId}-${stage}`,
    runId,
    stage,
    status: failed === -1 || index < failed ? "ok" : index === failed ? "fail" : "skipped",
    output: { stage },
    costUsdMicros: 1000 * (index + 1),
    startedAt: at(index),
    endedAt: at(index + 1),
  }));
}

export function buildRun(overrides: Partial<RunRow> = {}): RunRow {
  const id = overrides.id ?? "run-x";
  return {
    id,
    projectId: "p-hos",
    ticketRef: "HOS-3",
    pass: 1,
    status: "pass",
    mode: "fresh",
    overall: "pass",
    cases: [],
    stages: buildStageResults(id),
    ...overrides,
  };
}

/** `run-pass.json` plus its stage rows when the file has none (the frozen pack copy predates them). */
export function runPassRow(seed: Seed): RunRow {
  const run = clone(seed.runPass) as unknown as RunRow;
  return { ...run, stages: run.stages ?? buildStageResults(run.id) };
}

/** `run-fail-not-queued.json` as an API run: the `queueMustBeAbsent` test flag is not API data. */
export function runFailRow(seed: Seed): RunRow {
  const run = clone(seed.runFail);
  delete run.queueMustBeAbsent;
  const id = String(run.id);
  return buildRun({
    ...(run as Partial<RunRow>),
    cases: [{ acId: "AC-1", skillKey: "gotest-unit", status: "fail" }],
    stages: buildStageResults(id, { failAt: "S10" }),
  });
}

/** The other runs the console pages need: every status, and one run in each other project. */
export function extraRunRows(): RunRow[] {
  return [
    buildRun({
      id: "run-risk-1",
      ticketRef: "HOS-4",
      status: "risk",
      overall: "risk",
      cases: [{ acId: "AC-1", skillKey: "playwright-ui", status: "risk" }],
    }),
    buildRun({
      id: "run-risk-2",
      ticketRef: "HOS-1",
      pass: 2,
      mode: "retest",
      status: "risk",
      overall: "risk",
      cases: [{ acId: "AC-3", skillKey: "playwright-ui", status: "risk" }],
    }),
    buildRun({
      id: "run-running-1",
      ticketRef: "HOS-5",
      status: "running",
      overall: "running",
      cases: [],
      stages: buildStageResults("run-running-1", { until: "S04" }),
    }),
    buildRun({
      id: "run-kicked-1",
      ticketRef: "HOS-6",
      status: "kicked_back",
      overall: "kicked_back",
      cases: [],
      stages: buildStageResults("run-kicked-1", { failAt: "S01", until: "S01" }),
    }),
    buildRun({
      id: "run-loom-1",
      projectId: "p-loom",
      ticketRef: "LOOM-1",
      cases: [{ acId: "AC-1", skillKey: "gotest-unit", status: "pass" }],
    }),
    buildRun({
      id: "run-other-1",
      projectId: "p-other",
      ticketRef: "OTH-1",
      cases: [{ acId: "AC-1", skillKey: "python-api-pytest", status: "pass" }],
    }),
  ];
}

/** Fields `GET /v1/runs` lists (the contract `Run`), without `overall`, cases or stages. */
export function runSummary(run: RunRow): Json {
  return { id: run.id, projectId: run.projectId, ticketRef: run.ticketRef, pass: run.pass, status: run.status, mode: run.mode };
}

export function buildVerdict(run: RunRow): Json {
  return {
    overall: run.overall,
    pass: run.pass,
    projectId: run.projectId,
    runId: run.id,
    ticketRef: run.ticketRef,
    cases: run.cases,
  };
}

export function buildPlan(run: RunRow): Json {
  return {
    runId: run.id,
    projectId: run.projectId,
    ticketRef: run.ticketRef,
    state: run.status === "running" ? "awaiting_approval" : "approved",
    cases: run.cases,
  };
}
