import {
  getEnvironmentsResponse,
  postEnvironmentsByNameProbeResponse,
  postEnvironmentsResponse,
} from "@forge-qa/contracts/environments";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Json,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const environmentsKeys = {
  all: (project: string) => [project, "environments"] as const,
  list: (project: string, filter: Query = {}) => [project, "environments", "list", filter] as const,
};

const EnvironmentsPage = withCursor(getEnvironmentsResponse);

export const environmentsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, environmentsKeys.list(scope.project, filter), {
      path: "/v1/environments",
      schema: EnvironmentsPage,
      query: { ...filter },
    }),
};

export const useEnvironments = (filter?: Query) => useQuery(environmentsQueries.list(useScope(), filter));

export const useCreateEnvironment = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/environments",
    body: (vars: Json) => vars,
    response: postEnvironmentsResponse,
    idempotent: true,
    invalidate: (project) => [environmentsKeys.list(project)],
  });

/** Checks that the environment answers. */
export const useProbeEnvironment = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { name: string }) => `/v1/environments/${seg(vars.name)}/probe`,
    response: postEnvironmentsByNameProbeResponse,
    invalidate: (project) => [environmentsKeys.list(project)],
  });
