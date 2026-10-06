import { getSecretsResponse, postSecretsBody, postSecretsResponse } from "@forge-qa/contracts/secrets";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useDeleteMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const secretsKeys = {
  all: (project: string) => [project, "secrets"] as const,
  list: (project: string, filter: Query = {}) => [project, "secrets", "list", filter] as const,
};

const SecretsPage = withCursor(getSecretsResponse);

export const secretsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, secretsKeys.list(scope.project, filter), {
      path: "/v1/secrets",
      schema: SecretsPage,
      query: { ...filter },
    }),
};

/** Names and metadata of stored secrets. Values are never returned. */
export const useSecrets = (filter?: Query) => useQuery(secretsQueries.list(useScope(), filter));

export const useCreateSecret = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/secrets",
    body: (vars: z.input<typeof postSecretsBody>) => vars,
    request: postSecretsBody,
    response: postSecretsResponse,
    idempotent: true,
    invalidate: (project) => [secretsKeys.list(project)],
  });

export const useDeleteSecret = () =>
  useDeleteMutation({
    path: (vars: { name: string }) => `/v1/secrets/${seg(vars.name)}`,
    invalidate: (project) => [secretsKeys.list(project)],
  });
