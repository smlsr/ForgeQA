import { postClarificationsByIdAnswersBody } from "@forge-qa/contracts/clarifications";
import { ApiFailure, badRequest } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals } from "./scope";

export function clarificationsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/clarifications",
      op: "getClarifications",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.clarifications, queryEquals(ctx, "status", (row) => row.status)) }),
    },
    {
      method: "post",
      path: "/v1/clarifications/{id}/answers",
      op: "postClarificationsByIdAnswers",
      access: "by-id",
      async handle(ctx) {
        const clarification = findVisible(ctx, ctx.state.store.clarifications, param(ctx, "id"), "clarification not found");
        const { n, text } = await ctx.input(postClarificationsByIdAnswersBody);
        if (!clarification.questions.some((q) => q.n === n)) throw badRequest(`n: no question ${n}`);
        if (clarification.status === "answered") throw new ApiFailure(409, "conflict", "clarification is already answered");
        clarification.answers = [...clarification.answers.filter((a) => a.n !== n), { n, text }];
        if (clarification.questions.every((q) => clarification.answers.some((a) => a.n === q.n))) {
          clarification.status = "answered";
        }
        return { body: clarification };
      },
    },
  ]);
}
