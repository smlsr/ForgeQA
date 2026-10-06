import {
  getApprovalsResponse,
  postApprovalsByIdBody,
  postApprovalsByIdResponse,
} from "@forge-qa/contracts/approvals";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  dashboardKeys,
  getQuery,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";
import { runsKeys } from "./runs";

export const approvalsKeys = {
  all: (project: string) => [project, "approvals"] as const,
  list: (project: string, filter: Query = {}) => [project, "approvals", "list", filter] as const,
};

const ApprovalsPage = withCursor(getApprovalsResponse);

export const approvalsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, approvalsKeys.list(scope.project, filter), {
      path: "/v1/approvals",
      schema: ApprovalsPage,
      query: { ...filter },
    }),
};

/** Approvals inbox. Filters: kind, state. */
export const useApprovals = (filter?: Query) => useQuery(approvalsQueries.list(useScope(), filter));

export const useDecideApproval = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postApprovalsByIdBody> }) => `/v1/approvals/${seg(vars.id)}`,
    body: (vars) => vars.body,
    request: postApprovalsByIdBody,
    response: postApprovalsByIdResponse,
    invalidate: (project) => [approvalsKeys.list(project), runsKeys.all(project), dashboardKeys.summary(project)],
  });
