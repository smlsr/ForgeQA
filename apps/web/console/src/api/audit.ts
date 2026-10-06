import { getAuditResponse } from "@forge-qa/contracts/audit";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Query,
  type Scope,
  useScope,
  withCursor,
} from "./dashboard";

export const auditKeys = {
  all: (project: string) => [project, "audit"] as const,
  list: (project: string, filter: Query = {}) => [project, "audit", "list", filter] as const,
};

const AuditPage = withCursor(getAuditResponse);

export const auditQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, auditKeys.list(scope.project, filter), {
      path: "/v1/audit",
      schema: AuditPage,
      query: { ...filter },
    }),
};

/** Audit log. Page with the `cursor` filter. */
export const useAudit = (filter?: Query) => useQuery(auditQueries.list(useScope(), filter));
