import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { pageOf } from "./scope";

export function inventoryHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/inventory",
      op: "getInventory",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.inventory) }),
    },
    {
      method: "post",
      path: "/v1/inventory/rebuild",
      op: "postInventoryRebuild",
      access: "project",
      status: 202,
      handle: (ctx) => ({ status: 202, body: { id: ctx.state.nextId("job"), state: "queued", projectId: ctx.projectId } }),
    },
  ]);
}
