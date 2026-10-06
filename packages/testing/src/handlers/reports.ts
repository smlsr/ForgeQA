import { buildChangelog, buildMonthly } from "../fixtures/reports";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { pageOf, visible } from "./scope";

export function reportsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/reports/ledger",
      op: "getReportsLedger",
      access: "project",
      list: true,
      handle: (ctx) => ({ body: pageOf(ctx, ctx.state.store.ledger) }),
    },
    {
      method: "get",
      path: "/v1/reports/monthly",
      op: "getReportsMonthly",
      access: "project",
      handle: (ctx) => ({
        body: buildMonthly(ctx.projectId, ctx.url.searchParams.get("month") ?? "2026-10", visible(ctx, ctx.state.store.ledger)),
      }),
    },
    {
      method: "get",
      path: "/v1/reports/changelog",
      op: "getReportsChangelog",
      access: "project",
      handle: (ctx) => ({
        body: buildChangelog(ctx.url.searchParams.get("week") ?? "2026-W41", ctx.url.searchParams.get("audience") ?? "both"),
      }),
    },
  ]);
}
