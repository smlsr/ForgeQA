import {
  postStepsByIdCommentsBody,
  postStepsByIdReworkBody,
  postStepsByIdRejectBody,
  putStepsByIdBody,
} from "@forge-qa/contracts/steps";
import { buildStepComment } from "../fixtures/steps";
import { defineRoutes, type Ctx } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, visible } from "./scope";

export function stepsHandlers(state: MockState) {
  const stepSet = (ctx: Ctx) =>
    findVisible(ctx, ctx.state.store.stepSets, param(ctx, "id"), "step set not found");

  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/steps",
      op: "getSteps",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.stepSets) }),
    },
    { method: "get", path: "/v1/steps/{id}", op: "getStepsById", access: "by-id", handle: (ctx) => ({ body: stepSet(ctx) }) },
    {
      method: "put",
      path: "/v1/steps/{id}",
      op: "putStepsById",
      access: "by-id",
      status: 201,
      async handle(ctx) {
        const set = stepSet(ctx);
        const { steps, notes } = await ctx.input(putStepsByIdBody);
        set.steps = steps;
        set.revision = Number(set.revision) + 1;
        set.source = "human";
        set.status = "in_review";
        if (notes !== undefined) set.notes = notes;
        return { status: 201, body: set };
      },
    },
    {
      method: "get",
      path: "/v1/steps/{id}/comments",
      op: "getStepsByIdComments",
      access: "by-id",
      list: true,
      handle(ctx) {
        const set = stepSet(ctx);
        return { body: { items: visible(ctx, ctx.state.store.stepComments).filter((c) => c.stepSetId === set.id), nextCursor: null } };
      },
    },
    {
      method: "post",
      path: "/v1/steps/{id}/comments",
      op: "postStepsByIdComments",
      access: "by-id",
      status: 201,
      async handle(ctx) {
        const set = stepSet(ctx);
        const body = await ctx.input(postStepsByIdCommentsBody);
        const comment = buildStepComment({
          id: ctx.state.nextId("sc"),
          projectId: set.projectId,
          stepSetId: set.id,
          stepId: body.stepId ?? null,
          body: body.body,
          author: ctx.token?.subject ?? "unknown",
        });
        ctx.state.store.stepComments.push(comment);
        return { status: 201, body: comment };
      },
    },
    {
      method: "post",
      path: "/v1/steps/{id}/rework",
      op: "postStepsByIdRework",
      access: "by-id",
      status: 202,
      async handle(ctx) {
        const set = stepSet(ctx);
        const { instruction } = await ctx.input(postStepsByIdReworkBody);
        set.status = "rework_requested";
        return { status: 202, body: { id: set.id, status: set.status, instruction } };
      },
    },
    {
      method: "post",
      path: "/v1/steps/{id}/accept",
      op: "postStepsByIdAccept",
      access: "by-id",
      handle(ctx) {
        const set = stepSet(ctx);
        set.status = "accepted";
        return { body: set };
      },
    },
    {
      method: "post",
      path: "/v1/steps/{id}/reject",
      op: "postStepsByIdReject",
      access: "by-id",
      async handle(ctx) {
        const set = stepSet(ctx);
        const { reason } = await ctx.input(postStepsByIdRejectBody);
        set.status = "rejected";
        set.rejectReason = reason;
        return { body: set };
      },
    },
  ]);
}
