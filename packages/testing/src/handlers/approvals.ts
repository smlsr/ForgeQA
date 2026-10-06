import { postApprovalsByIdBody } from "@forge-qa/contracts/approvals";
import { ApiFailure } from "../failure";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { findVisible, pageOf, param, queryEquals } from "./scope";

export function approvalsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/approvals",
      op: "getApprovals",
      access: "project",
      list: true,
      handle: (ctx) => ({
        body: pageOf(ctx, ctx.state.store.approvals, (row) =>
          queryEquals<typeof row>(ctx, "kind", (r) => r.kind)(row) && queryEquals<typeof row>(ctx, "state", (r) => r.state)(row),
        ),
      }),
    },
    {
      method: "post",
      path: "/v1/approvals/{id}",
      op: "postApprovalsById",
      access: "by-id",
      async handle(ctx) {
        const approval = findVisible(ctx, ctx.state.store.approvals, param(ctx, "id"), "approval not found");
        const { decision, reason } = await ctx.input(postApprovalsByIdBody);
        if (approval.state !== "pending") throw new ApiFailure(409, "conflict", `approval is already ${approval.state}`);
        approval.state = decision === "approve" ? "approved" : "rejected";
        if (reason !== undefined) approval.reason = reason;
        return { body: approval };
      },
    },
  ]);
}
