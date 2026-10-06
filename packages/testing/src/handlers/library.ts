import {
  getLibraryResponse,
  postLibraryByIdApproveBody,
  postLibrarySearchBody,
} from "@forge-qa/contracts/library";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals, visible } from "./scope";

export function libraryHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/library",
      op: "getLibrary",
      access: "project",
      list: true,
      schema: getLibraryResponse,
      handle: (ctx) => ({
        body: pageOf(ctx, ctx.state.store.library, (row) => {
          const ac = ctx.url.searchParams.get("ac");
          return (
            queryEquals<typeof row>(ctx, "area", (r) => r.area)(row) &&
            queryEquals<typeof row>(ctx, "skill", (r) => r.skillKey)(row) &&
            (ac === null || row.acs.includes(ac))
          );
        }),
      }),
    },
    {
      method: "post",
      path: "/v1/library/search",
      op: "postLibrarySearch",
      access: "project",
      handle: async (ctx) => {
        const { skillKey } = await ctx.input(postLibrarySearchBody);
        const items = visible(ctx, ctx.state.store.library).filter((row) => skillKey === undefined || row.skillKey === skillKey);
        return { body: { items, nextCursor: null } };
      },
    },
    {
      method: "get",
      path: "/v1/library/{id}",
      op: "getLibraryById",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.library, param(ctx, "id"), "library item not found") }),
    },
    {
      method: "get",
      path: "/v1/library/{id}/versions",
      op: "getLibraryByIdVersions",
      access: "by-id",
      handle(ctx) {
        const item = findVisible(ctx, ctx.state.store.library, param(ctx, "id"), "library item not found");
        return { body: { items: [{ id: item.id, version: item.version, approval: item.approval }], nextCursor: null } };
      },
    },
    {
      method: "post",
      path: "/v1/library/{id}/approve",
      op: "postLibraryByIdApprove",
      access: "by-id",
      async handle(ctx) {
        const item = findVisible(ctx, ctx.state.store.library, param(ctx, "id"), "library item not found");
        const { approval } = await ctx.input(postLibraryByIdApproveBody);
        item.approval = approval;
        return { body: item };
      },
    },
  ]);
}
