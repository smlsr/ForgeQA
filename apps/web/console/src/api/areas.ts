import { getAreasResponse, postAreasResponse, putAreasBySlugResponse } from "@forge-qa/contracts/areas";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Json,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useDeleteMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const areasKeys = {
  all: (project: string) => [project, "areas"] as const,
  list: (project: string, filter: Query = {}) => [project, "areas", "list", filter] as const,
};

const AreasPage = withCursor(getAreasResponse);

export const areasQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, areasKeys.list(scope.project, filter), {
      path: "/v1/areas",
      schema: AreasPage,
      query: { ...filter },
    }),
};

export const useAreas = (filter?: Query) => useQuery(areasQueries.list(useScope(), filter));

export const useCreateArea = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/areas",
    body: (vars: Json) => vars,
    response: postAreasResponse,
    idempotent: true,
    invalidate: (project) => [areasKeys.list(project)],
  });

export const useUpdateArea = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { slug: string; body: Json }) => `/v1/areas/${seg(vars.slug)}`,
    body: (vars) => vars.body,
    response: putAreasBySlugResponse,
    invalidate: (project) => [areasKeys.list(project)],
  });

export const useDeleteArea = () =>
  useDeleteMutation({
    path: (vars: { slug: string }) => `/v1/areas/${seg(vars.slug)}`,
    invalidate: (project) => [areasKeys.list(project)],
  });
