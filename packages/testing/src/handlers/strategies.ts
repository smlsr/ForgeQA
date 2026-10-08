import {
  postStrategiesProposalsBody,
  postStrategiesProposalsByIdBody,
  putStrategiesByKeyBody,
} from "@forge-qa/contracts/strategies";
import { buildProposal, buildStrategy } from "../fixtures/strategies";
import { ApiFailure } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param } from "./scope";

const DECISION_STATE = { approve: "approved", reject: "rejected", request_changes: "changes_requested" } as const;

export function strategiesHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/strategies",
      op: "getStrategies",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.strategies) }),
    },
    {
      method: "get",
      path: "/v1/strategies/proposals",
      op: "getStrategiesProposals",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.proposals) }),
    },
    {
      method: "post",
      path: "/v1/strategies/proposals",
      op: "postStrategiesProposals",
      access: "project",
      status: 201,
      async handle(ctx) {
        const { text } = await ctx.input(postStrategiesProposalsBody);
        const proposal = buildProposal({ id: ctx.state.nextId("sp"), projectId: ctx.projectId, text });
        ctx.state.store.proposals.push(proposal);
        return { status: 201, body: proposal };
      },
    },
    {
      method: "get",
      path: "/v1/strategies/proposals/{id}",
      op: "getStrategiesProposalsById",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.proposals, param(ctx, "id"), "proposal not found") }),
    },
    {
      method: "post",
      path: "/v1/strategies/proposals/{id}",
      op: "postStrategiesProposalsById",
      access: "by-id",
      async handle(ctx) {
        const proposal = findVisible(ctx, ctx.state.store.proposals, param(ctx, "id"), "proposal not found");
        const { decision, comment } = await ctx.input(postStrategiesProposalsByIdBody);
        if (proposal.state !== "pending") throw new ApiFailure(409, "conflict", `proposal is already ${proposal.state}`);
        proposal.state = DECISION_STATE[decision];
        if (comment !== undefined) proposal.comment = comment;
        return { body: proposal };
      },
    },
    {
      method: "get",
      path: "/v1/strategies/selections",
      op: "getStrategiesSelections",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.selections) }),
    },
    {
      method: "get",
      path: "/v1/strategies/{key}",
      op: "getStrategiesByKey",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.strategies, param(ctx, "key"), "strategy not found", "key") }),
    },
    {
      method: "put",
      path: "/v1/strategies/{key}",
      op: "putStrategiesByKey",
      access: "project",
      async handle(ctx) {
        const body = await ctx.input(putStrategiesByKeyBody);
        const { strategies } = ctx.state.store;
        const existing = strategies.find((s) => s.key === param(ctx, "key") && s.projectId === ctx.projectId);
        if (existing === undefined) {
          const created = buildStrategy({ ...body, id: body.key, projectId: ctx.projectId, version: 1 });
          strategies.push(created);
          return { body: created };
        }
        Object.assign(existing, body, { version: Number(existing.version) + 1 });
        return { body: existing };
      },
    },
  ]);
}
