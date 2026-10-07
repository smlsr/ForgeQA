import { postMemoryEntriesByIdConfirmBody } from "@forge-qa/contracts/memory";
import { z } from "zod";
import { buildMemoryEntry, renderMemory } from "../fixtures/memory";
import { notFound } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals } from "./scope";

const NewEntryBody = z.object({ text: z.string().min(1), kind: z.string().optional() });

export function memoryHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/memory",
      op: "getMemory",
      access: "project",
      handle: (ctx) => ({
        body: { projectId: ctx.projectId, markdown: renderMemory(ctx.state.store.memoryEntries, ctx.projectId) },
      }),
    },
    {
      method: "get",
      path: "/v1/memory/render",
      op: "getMemoryRender",
      access: "project",
      handle: (ctx) => ({
        body: { projectId: ctx.projectId, markdown: renderMemory(ctx.state.store.memoryEntries, ctx.projectId) },
      }),
    },
    {
      method: "get",
      path: "/v1/memory/entries",
      op: "getMemoryEntries",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.memoryEntries, queryEquals(ctx, "status", (row) => row.status)) }),
    },
    {
      method: "post",
      path: "/v1/memory/entries",
      op: "postMemoryEntries",
      access: "project",
      status: 201,
      async handle(ctx) {
        const { text, kind } = await ctx.input(NewEntryBody);
        const entry = buildMemoryEntry({
          id: ctx.state.nextId("me"),
          projectId: ctx.projectId,
          text,
          kind: kind ?? "fact",
          status: "proposed",
        });
        ctx.state.store.memoryEntries.push(entry);
        return { status: 201, body: entry };
      },
    },
    {
      method: "post",
      path: "/v1/memory/entries/{id}/confirm",
      op: "postMemoryEntriesByIdConfirm",
      access: "by-id",
      async handle(ctx) {
        const entry = findVisible(ctx, ctx.state.store.memoryEntries, param(ctx, "id"), "memory entry not found");
        const { decision } = await ctx.input(postMemoryEntriesByIdConfirmBody);
        entry.status = decision === "confirm" ? "confirmed" : "rejected";
        return { body: entry };
      },
    },
    {
      method: "delete",
      path: "/v1/memory/entries/{id}",
      op: "deleteMemoryEntriesById",
      access: "by-id",
      status: 204,
      handle(ctx) {
        const entry = findVisible(ctx, ctx.state.store.memoryEntries, param(ctx, "id"), "memory entry not found");
        const { memoryEntries } = ctx.state.store;
        const index = memoryEntries.indexOf(entry);
        if (index === -1) throw notFound("memory entry not found");
        memoryEntries.splice(index, 1);
        return { status: 204 };
      },
    },
  ]);
}
