import { postRepoProposeBody } from "@forge-qa/contracts/repo";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { pageOf } from "./scope";

export function repoHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/repo/tree",
      op: "getRepoTree",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.repoTree) }),
    },
    {
      method: "post",
      path: "/v1/repo/propose",
      op: "postRepoPropose",
      access: "project",
      status: 201,
      async handle(ctx) {
        const { paths, message } = await ctx.input(postRepoProposeBody);
        return { status: 201, body: { id: ctx.state.nextId("pr"), state: "proposed", paths, message, projectId: ctx.projectId } };
      },
    },
  ]);
}
