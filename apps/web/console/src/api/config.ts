import {
  getConfigApplicabilityResponse,
  getConfigByKindResponse,
  getConfigResponse,
  getConfigRevisionsResponse,
  postConfigRevisionsByIdRollbackResponse,
  postConfigSyncBody,
  postConfigSyncResponse,
  putConfigApplicabilityResponse,
  putConfigByKindResponse,
} from "@forge-qa/contracts/config";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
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

export const configKeys = {
  all: (project: string) => [project, "config"] as const,
  overview: (project: string) => [project, "config", "overview"] as const,
  kind: (project: string, kind: string) => [project, "config", "kind", kind] as const,
  revisions: (project: string, filter: Query = {}) => [project, "config", "revisions", filter] as const,
  applicability: (project: string) => [project, "config", "applicability"] as const,
};

const ConfigRevisionsPage = withCursor(getConfigRevisionsResponse);

export const configQueries = {
  overview: (scope: Scope) =>
    getQuery(scope, configKeys.overview(scope.project), { path: "/v1/config", schema: getConfigResponse }),
  kind: (scope: Scope, kind: string) =>
    getQuery(scope, configKeys.kind(scope.project, kind), { path: `/v1/config/${seg(kind)}`, schema: getConfigByKindResponse }),
  revisions: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, configKeys.revisions(scope.project, filter), {
      path: "/v1/config/revisions",
      schema: ConfigRevisionsPage,
      query: { ...filter },
    }),
  applicability: (scope: Scope) =>
    getQuery(scope, configKeys.applicability(scope.project), { path: "/v1/config/applicability", schema: getConfigApplicabilityResponse }),
};

/** Every config kind of the project. */
export const useConfigOverview = () => useQuery(configQueries.overview(useScope()));
export const useConfigKind = (kind: string) => useQuery(configQueries.kind(useScope(), kind));
export const useConfigRevisions = (filter?: Query) => useQuery(configQueries.revisions(useScope(), filter));
/** Which test kinds apply to which areas. */
export const useApplicability = () => useQuery(configQueries.applicability(useScope()));

/** Saves one config kind as a new revision. */
export const useSaveConfig = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { kind: string; body: Json }) => `/v1/config/${seg(vars.kind)}`,
    body: (vars) => vars.body,
    response: putConfigByKindResponse,
    invalidate: (project, vars) => [configKeys.kind(project, vars.kind), configKeys.overview(project), configKeys.revisions(project)],
  });

export const useRollbackConfig = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/config/revisions/${seg(vars.id)}/rollback`,
    response: postConfigRevisionsByIdRollbackResponse,
    invalidate: (project) => [configKeys.all(project)],
  });

/** Pushes the config to the repository or pulls it back. */
export const useSyncConfig = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/config/sync",
    body: (vars: z.input<typeof postConfigSyncBody>) => vars,
    request: postConfigSyncBody,
    response: postConfigSyncResponse,
    idempotent: true,
    invalidate: (project) => [configKeys.all(project)],
  });

export const useSaveApplicability = () =>
  useApiMutation({
    method: "PUT",
    path: () => "/v1/config/applicability",
    body: (vars: Json) => vars,
    response: putConfigApplicabilityResponse,
    invalidate: (project) => [configKeys.applicability(project)],
  });
