import {
  getRunsResponse,
  postRunsByIdPlanBody,
  postRunsByIdResumeBody,
  RunDetailSchema,
  startRunBody,
  startRunResponse,
} from "@forge-qa/contracts/runs";
import type { z } from "zod";
import { buildPlan, buildVerdict, runSummary, type RunRow } from "../fixtures/runs";
import { ApiFailure, notFound } from "../failure";
import { defineRoutes, type Ctx } from "../kit";
import { sseResponse, type SseEvent } from "../sse";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals } from "./scope";

const FINISHED = new Set(["pass", "fail", "risk"]);

/** Bus events of a run, derived from its stage rows: started, one per stage, then finished or kicked back. */
export function runEvents(run: RunRow): SseEvent[] {
  const events: Omit<SseEvent, "id">[] = [
    {
      event: "com.forgeqa.run.started",
      data: { runId: run.id, projectId: run.projectId, ticketRef: run.ticketRef, pass: run.pass, mode: run.mode },
    },
    ...run.stages.map((stage) => ({
      event: "com.forgeqa.stage.completed",
      data: { runId: run.id, stage: stage.stage, status: stage.status, costUsdMicros: stage.costUsdMicros },
    })),
  ];
  if (FINISHED.has(run.overall)) {
    events.push({
      event: "com.forgeqa.run.finished",
      data: { runId: run.id, overall: run.overall, projectId: run.projectId, ticketRef: run.ticketRef, pass: run.pass },
    });
  } else if (run.overall === "kicked_back") {
    events.push({
      event: "com.forgeqa.run.kicked_back",
      data: { runId: run.id, projectId: run.projectId, ticketRef: run.ticketRef, reason: "readiness gate failed", missing: [] },
    });
  }
  return events.map((event, index) => ({ id: index + 1, ...event }));
}

function findRun(ctx: Ctx): RunRow {
  return findVisible(ctx, ctx.state.store.runs, param(ctx, "id"), "run not found");
}

function startRun(ctx: Ctx, state: MockState, body: z.output<typeof startRunBody>) {
  const ticket = state.store.tickets.find((t) => t.ref === body.ticketRef && ctx.inScope(t));
  if (ticket === undefined) throw notFound("ticket not found");
  const key = ctx.request.headers.get("Idempotency-Key");
  const fingerprint = JSON.stringify([ctx.projectId, body]);
  const remembered = key === null ? undefined : state.idempotency.get(`${ctx.projectId}:${key}`);
  if (remembered !== undefined) {
    if (remembered.fingerprint !== fingerprint) {
      throw new ApiFailure(409, "idempotency_conflict", "Idempotency-Key was used with a different body");
    }
    return { status: remembered.status, body: remembered.body };
  }
  const id = state.nextId("run");
  const run: RunRow = {
    id,
    projectId: ctx.projectId,
    ticketRef: body.ticketRef,
    pass:
      Math.max(
        0,
        ...state.store.runs.filter((r) => r.projectId === ctx.projectId && r.ticketRef === body.ticketRef).map((r) => r.pass),
      ) + 1,
    status: "queued",
    mode: body.mode ?? "fresh",
    overall: "running",
    cases: [],
    stages: [],
  };
  state.store.runs.push(run);
  const reply = { status: 202, body: runSummary(run) };
  if (key !== null) state.idempotency.set(`${ctx.projectId}:${key}`, { fingerprint, ...reply });
  return reply;
}

export function runsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/runs",
      op: "getRuns",
      access: "project",
      list: true,
      schema: getRunsResponse,
      handle(ctx) {
        const page = pageOf(
          ctx,
          ctx.state.store.runs,
          (run) => queryEquals<RunRow>(ctx, "status", (r) => r.status)(run) && queryEquals<RunRow>(ctx, "ticketRef", (r) => r.ticketRef)(run),
        );
        return { body: { ...page, items: page.items.map(runSummary) } };
      },
    },
    {
      method: "post",
      path: "/v1/runs",
      op: "startRun",
      access: "project",
      status: 202,
      schema: startRunResponse,
      async handle(ctx) {
        return startRun(ctx, ctx.state, await ctx.input(startRunBody));
      },
    },
    {
      method: "get",
      path: "/v1/runs/{id}",
      op: "getRunsById",
      access: "by-id",
      schema: RunDetailSchema,
      handle: (ctx) => ({ body: findRun(ctx) }),
    },
    {
      method: "get",
      path: "/v1/runs/{id}/events",
      op: "getRunsByIdEvents",
      access: "by-id",
      handle(ctx) {
        const run = findRun(ctx);
        return sseResponse(runEvents(run), {
          lastEventId: ctx.request.headers.get("Last-Event-ID"),
          keepOpen: !FINISHED.has(run.overall) && run.overall !== "kicked_back",
          signal: ctx.request.signal,
        });
      },
    },
    {
      method: "get",
      path: "/v1/runs/{id}/stages",
      op: "getRunsByIdStages",
      access: "by-id",
      handle: (ctx) => ({ body: { items: findRun(ctx).stages, nextCursor: null } }),
    },
    {
      method: "get",
      path: "/v1/runs/{id}/verdict",
      op: "getRunsByIdVerdict",
      access: "by-id",
      handle(ctx) {
        const run = findRun(ctx);
        if (run.overall === "running") throw notFound("verdict not found");
        return { body: buildVerdict(run) };
      },
    },
    {
      method: "get",
      path: "/v1/runs/{id}/plan",
      op: "getRunsByIdPlan",
      access: "by-id",
      handle: (ctx) => ({ body: buildPlan(findRun(ctx)) }),
    },
    {
      method: "post",
      path: "/v1/runs/{id}/plan",
      op: "postRunsByIdPlan",
      access: "by-id",
      async handle(ctx) {
        const run = findRun(ctx);
        const { decision, reason } = await ctx.input(postRunsByIdPlanBody);
        return { body: { ...buildPlan(run), decision, state: decision === "approve" ? "approved" : "rework_requested", reason } };
      },
    },
    {
      method: "post",
      path: "/v1/runs/{id}/resume",
      op: "postRunsByIdResume",
      access: "by-id",
      status: 202,
      async handle(ctx) {
        const run = findRun(ctx);
        const { fromStage } = await ctx.input(postRunsByIdResumeBody);
        run.status = "running";
        run.overall = "running";
        return { status: 202, body: { id: run.id, status: run.status, fromStage: fromStage ?? null } };
      },
    },
    {
      method: "post",
      path: "/v1/runs/{id}/cancel",
      op: "postRunsByIdCancel",
      access: "by-id",
      handle(ctx) {
        const run = findRun(ctx);
        run.status = "cancelled";
        return { body: { id: run.id, status: run.status } };
      },
    },
  ]);
}
