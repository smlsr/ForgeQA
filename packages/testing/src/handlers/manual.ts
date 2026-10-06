import {
  getQueueManualResponse,
  ManualItemSchema,
  postQueueManualByIdAcceptBody,
  postQueueManualByIdRejectBody,
  postQueueManualByIdSubmitBody,
  postQueueManualStartBody,
  putQueueManualByIdAcsBody,
} from "@forge-qa/contracts/manual";
import { at } from "../fixtures/common";
import { buildEvidence, buildManualItem, type ManualItemRow } from "../fixtures/manual";
import { ApiFailure, badRequest, notFound } from "../failure";
import { defineRoutes, type Ctx } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals, visible } from "./scope";

const EVIDENCE_KINDS = new Set(["screenshot", "video", "log", "note", "other"]);

function summary(item: ManualItemRow) {
  return { id: item.id, runId: item.runId, state: item.state, slaDueAt: item.slaDueAt };
}

export function manualHandlers(state: MockState) {
  const item = (ctx: Ctx) => findVisible(ctx, ctx.state.store.manualItems, param(ctx, "id"), "review not found");
  const decide = (ctx: Ctx, next: ManualItemRow["state"]) => {
    const found = item(ctx);
    found.state = next;
    return { body: summary(found) };
  };

  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/queue/work",
      op: "getQueueWork",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.workItems, queryEquals(ctx, "state", (row) => row.state)) }),
    },
    {
      method: "get",
      path: "/v1/queue/manual",
      op: "getQueueManual",
      access: "project",
      list: true,
      schema: getQueueManualResponse,
      handle(ctx) {
        const page = pageOf(ctx, ctx.state.store.manualItems, queryEquals(ctx, "state", (row) => row.state));
        return { body: { ...page, items: page.items.map(summary) } };
      },
    },
    {
      method: "post",
      path: "/v1/queue/manual/start",
      op: "postQueueManualStart",
      access: "project",
      status: 201,
      async handle(ctx) {
        const { ticketRef } = await ctx.input(postQueueManualStartBody);
        const ticket = ctx.state.store.tickets.find((t) => t.ref === ticketRef && t.projectId === ctx.projectId);
        if (ticket === undefined) throw notFound("ticket not found");
        const run = ctx.state.store.runs.filter((r) => r.projectId === ctx.projectId && r.ticketRef === ticketRef).at(-1);
        if (run === undefined) throw notFound("run not found");
        if (run.overall === "fail") throw new ApiFailure(409, "conflict", "a failed run is not manually reviewed");
        const created = buildManualItem({
          id: ctx.state.nextId("mq"),
          projectId: ctx.projectId,
          runId: run.id,
          ticketRef,
          state: "pending",
          acs: (ticket.acceptanceCriteria as { id: string }[]).map((ac) => ({ acId: ac.id, status: "untested" })),
        });
        ctx.state.store.manualItems.push(created);
        return { status: 201, body: created };
      },
    },
    {
      method: "get",
      path: "/v1/queue/manual/{id}",
      op: "getQueueManualById",
      access: "by-id",
      handle(ctx) {
        const found = item(ctx);
        return { body: { ...found, evidence: ctx.state.store.evidence.filter((e) => e.queueId === found.id) } };
      },
    },
    {
      method: "post",
      path: "/v1/queue/manual/{id}/accept",
      op: "postQueueManualByIdAccept",
      access: "by-id",
      schema: ManualItemSchema,
      async handle(ctx) {
        await ctx.input(postQueueManualByIdAcceptBody);
        return decide(ctx, "accepted");
      },
    },
    {
      method: "post",
      path: "/v1/queue/manual/{id}/reject",
      op: "postQueueManualByIdReject",
      access: "by-id",
      schema: ManualItemSchema,
      async handle(ctx) {
        await ctx.input(postQueueManualByIdRejectBody);
        return decide(ctx, "rejected");
      },
    },
    {
      method: "put",
      path: "/v1/queue/manual/{id}/acs",
      op: "putQueueManualByIdAcs",
      access: "by-id",
      async handle(ctx) {
        const found = item(ctx);
        const { results } = await ctx.input(putQueueManualByIdAcsBody);
        found.acs = results.map((r) => ({ acId: r.acId, status: r.status, ...(r.comment === undefined ? {} : { comment: r.comment }) }));
        found.state = "in_review";
        return { body: found };
      },
    },
    {
      method: "get",
      path: "/v1/queue/manual/{id}/evidence",
      op: "getQueueManualByIdEvidence",
      access: "by-id",
      list: true,
      handle(ctx) {
        const found = item(ctx);
        return { body: { items: visible(ctx, ctx.state.store.evidence).filter((e) => e.queueId === found.id), nextCursor: null } };
      },
    },
    {
      method: "post",
      path: "/v1/queue/manual/{id}/evidence",
      op: "postQueueManualByIdEvidence",
      access: "by-id",
      status: 201,
      async handle(ctx) {
        const found = item(ctx);
        let form: FormData;
        try {
          form = await ctx.request.formData();
        } catch {
          throw badRequest("evidence must be multipart/form-data");
        }
        const file = form.get("file");
        const kind = String(form.get("kind") ?? "");
        if (!(file instanceof File)) throw badRequest("file: a file part is required");
        if (!EVIDENCE_KINDS.has(kind)) throw badRequest("kind: must be screenshot, video, log, note or other");
        const acId = form.get("acId");
        const caption = form.get("caption");
        const evidence = buildEvidence({
          id: ctx.state.nextId("ev"),
          projectId: found.projectId,
          queueId: found.id,
          kind,
          acId: typeof acId === "string" ? acId : null,
          caption: typeof caption === "string" ? caption : "",
          filename: file.name,
          contentType: file.type,
          bytes: file.size,
          createdAt: at(60),
        });
        ctx.state.store.evidence.push(evidence);
        return { status: 201, body: evidence };
      },
    },
    {
      method: "get",
      path: "/v1/queue/manual/{id}/evidence/{evidenceId}",
      op: "getQueueManualByIdEvidenceByEvidenceId",
      access: "by-id",
      handle(ctx) {
        const found = item(ctx);
        const evidence = ctx.state.store.evidence.find((e) => e.id === param(ctx, "evidenceId") && e.queueId === found.id);
        if (evidence === undefined) throw notFound("evidence not found");
        return { body: evidence };
      },
    },
    {
      method: "delete",
      path: "/v1/queue/manual/{id}/evidence/{evidenceId}",
      op: "deleteQueueManualByIdEvidenceByEvidenceId",
      access: "by-id",
      status: 204,
      handle(ctx) {
        const found = item(ctx);
        const { evidence } = ctx.state.store;
        const index = evidence.findIndex((e) => e.id === param(ctx, "evidenceId") && e.queueId === found.id);
        if (index === -1) throw notFound("evidence not found");
        evidence.splice(index, 1);
        return { status: 204 };
      },
    },
    {
      method: "post",
      path: "/v1/queue/manual/{id}/submit",
      op: "postQueueManualByIdSubmit",
      access: "by-id",
      async handle(ctx) {
        const found = item(ctx);
        const { overall, comment } = await ctx.input(postQueueManualByIdSubmitBody);
        const next = { pass: "accepted", accept_risk: "accepted", fail: "rejected", request_test_fix: "test_fix" } as const;
        found.state = next[overall];
        return { body: { ...found, overall, comment: comment ?? null } };
      },
    },
  ]);
}
