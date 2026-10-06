import { postVoiceScenariosBody } from "@forge-qa/contracts/voice";
import { buildVoiceScenario } from "../fixtures/voice";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param } from "./scope";

export function voiceHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/voice/scenarios",
      op: "getVoiceScenarios",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.voiceScenarios) }),
    },
    {
      method: "post",
      path: "/v1/voice/scenarios",
      op: "postVoiceScenarios",
      access: "project",
      status: 201,
      async handle(ctx) {
        const body = await ctx.input(postVoiceScenariosBody);
        const scenario = buildVoiceScenario({ ...body, id: ctx.state.nextId("vs"), projectId: ctx.projectId, state: "draft" });
        ctx.state.store.voiceScenarios.push(scenario);
        return { status: 201, body: scenario };
      },
    },
    {
      method: "get",
      path: "/v1/voice/scenarios/{id}",
      op: "getVoiceScenariosById",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.voiceScenarios, param(ctx, "id"), "scenario not found") }),
    },
    {
      method: "post",
      path: "/v1/voice/scenarios/{id}/run",
      op: "postVoiceScenariosByIdRun",
      access: "by-id",
      status: 202,
      handle(ctx) {
        const scenario = findVisible(ctx, ctx.state.store.voiceScenarios, param(ctx, "id"), "scenario not found");
        return { status: 202, body: { id: ctx.state.nextId("vr"), scenarioId: scenario.id, state: "queued" } };
      },
    },
    {
      method: "get",
      path: "/v1/voice/routes",
      op: "getVoiceRoutes",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.voiceRoutes) }),
    },
  ]);
}
