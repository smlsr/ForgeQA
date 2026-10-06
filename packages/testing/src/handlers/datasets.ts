import { z } from "zod";
import { buildDataset } from "../fixtures/datasets";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param } from "./scope";

const NewDatasetBody = z.object({ name: z.string().min(1), seed: z.number().int().optional() });

export function datasetsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/datasets",
      op: "getDatasets",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.datasets) }),
    },
    {
      method: "post",
      path: "/v1/datasets",
      op: "postDatasets",
      access: "project",
      status: 201,
      async handle(ctx) {
        const { name, seed } = await ctx.input(NewDatasetBody);
        const dataset = buildDataset({ id: ctx.state.nextId("ds"), projectId: ctx.projectId, name, seed: seed ?? 0 });
        ctx.state.store.datasets.push(dataset);
        return { status: 201, body: dataset };
      },
    },
    {
      method: "get",
      path: "/v1/datasets/{id}",
      op: "getDatasetsById",
      access: "by-id",
      handle: (ctx) => ({ body: findVisible(ctx, ctx.state.store.datasets, param(ctx, "id"), "dataset not found") }),
    },
  ]);
}
