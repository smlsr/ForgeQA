import { getTenantsResponse, postTenantsResponse } from "@forge-qa/contracts/tenants";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Json,
  type Query,
  type Scope,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const tenantsKeys = {
  all: (project: string) => [project, "tenants"] as const,
  list: (project: string, filter: Query = {}) => [project, "tenants", "list", filter] as const,
};

const TenantsPage = withCursor(getTenantsResponse);

export const tenantsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, tenantsKeys.list(scope.project, filter), {
      path: "/v1/tenants",
      schema: TenantsPage,
      query: { ...filter },
    }),
};

/** Tenants (platform administrators only). */
export const useTenants = (filter?: Query) => useQuery(tenantsQueries.list(useScope(), filter));

export const useCreateTenant = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/tenants",
    body: (vars: Json) => vars,
    response: postTenantsResponse,
    idempotent: true,
    invalidate: (project) => [tenantsKeys.list(project)],
  });
