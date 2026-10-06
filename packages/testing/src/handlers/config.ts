import { z } from "zod";
import { notFound } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { pageOf, param } from "./scope";

const ConfigBody = z.object({}).catchall(z.unknown());

export function configHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/config",
      op: "getConfig",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.configs) }),
    },
    {
      method: "get",
      path: "/v1/config/revisions",
      op: "getConfigRevisions",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.configRevisions) }),
    },
    {
      method: "get",
      path: "/v1/config/{kind}",
      op: "getConfigByKind",
      access: "project",
      handle(ctx) {
        const config = ctx.state.store.configs.find((c) => c.kind === param(ctx, "kind") && c.projectId === ctx.projectId);
        if (config === undefined) throw notFound("config not found");
        return { body: config };
      },
    },
    {
      method: "put",
      path: "/v1/config/{kind}",
      op: "putConfigByKind",
      access: "project",
      async handle(ctx) {
        const config = ctx.state.store.configs.find((c) => c.kind === param(ctx, "kind") && c.projectId === ctx.projectId);
        if (config === undefined) throw notFound("config not found");
        config.value = await ctx.input(ConfigBody);
        config.revision += 1;
        ctx.state.store.configRevisions.push({
          id: ctx.state.nextId("cr"),
          projectId: ctx.projectId,
          kind: config.kind,
          revision: config.revision,
          actor: ctx.token?.subject ?? "unknown",
          createdAt: new Date(0).toISOString(),
        });
        return { body: config };
      },
    },
  ]);
}
