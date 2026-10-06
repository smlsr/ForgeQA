import { paginate } from "../pagination";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";

export function auditHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/audit",
      op: "getAudit",
      access: "admin",
      list: true,
      handle(ctx) {
        const actor = ctx.url.searchParams.get("actor");
        const action = ctx.url.searchParams.get("action");
        const rows = ctx.state.store.audit.filter(
          (row) =>
            row.tenantId === ctx.token?.tenantId &&
            (actor === null || row.actor === actor) &&
            (action === null || row.action === action),
        );
        return { body: paginate(ctx.url, rows) };
      },
    },
  ]);
}
