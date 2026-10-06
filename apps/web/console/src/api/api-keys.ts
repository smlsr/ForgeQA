import { getApiKeysResponse, postApiKeysResponse } from "@forge-qa/contracts/api-keys";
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

export const apiKeysKeys = {
  all: (project: string) => [project, "api-keys"] as const,
  list: (project: string, filter: Query = {}) => [project, "api-keys", "list", filter] as const,
};

const ApiKeysPage = withCursor(getApiKeysResponse);

export const apiKeysQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, apiKeysKeys.list(scope.project, filter), {
      path: "/v1/api-keys",
      schema: ApiKeysPage,
      query: { ...filter },
    }),
};

/** API keys of the project. The secret is shown once, when the key is created. */
export const useApiKeys = (filter?: Query) => useQuery(apiKeysQueries.list(useScope(), filter));

/** The answer holds the key secret; keep it in the mutation result, never in a cache. */
export const useCreateApiKey = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/api-keys",
    body: (vars: Json) => vars,
    response: postApiKeysResponse,
    idempotent: true,
    invalidate: (project) => [apiKeysKeys.list(project)],
  });

export const useRevokeApiKey = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/api-keys/${seg(vars.id)}`,
    invalidate: (project) => [apiKeysKeys.list(project)],
  });
