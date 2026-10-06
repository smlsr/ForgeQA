import {
  getStrategiesByKeyResponse,
  getStrategiesByKeyVersionsResponse,
  getStrategiesProposalsByIdResponse,
  getStrategiesProposalsResponse,
  getStrategiesResponse,
  postStrategiesProposalsBody,
  postStrategiesProposalsByIdBody,
  postStrategiesProposalsByIdResponse,
  postStrategiesProposalsResponse,
  postStrategiesResponse,
  putStrategiesByKeyBody,
  putStrategiesByKeyResponse,
} from "@forge-qa/contracts/strategies";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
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

export const strategiesKeys = {
  all: (project: string) => [project, "strategies"] as const,
  list: (project: string, filter: Query = {}) => [project, "strategies", "list", filter] as const,
  detail: (project: string, key: string) => [project, "strategies", "detail", key] as const,
  versions: (project: string, key: string, filter: Query = {}) => [project, "strategies", "versions", key, filter] as const,
  proposals: (project: string, filter: Query = {}) => [project, "strategies", "proposals", filter] as const,
  proposal: (project: string, id: string) => [project, "strategies", "proposal", id] as const,
};

const StrategiesPage = withCursor(getStrategiesResponse);
const StrategyVersionsPage = withCursor(getStrategiesByKeyVersionsResponse);
const StrategyProposalsPage = withCursor(getStrategiesProposalsResponse);

export const strategiesQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, strategiesKeys.list(scope.project, filter), {
      path: "/v1/strategies",
      schema: StrategiesPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, key: string) =>
    getQuery(scope, strategiesKeys.detail(scope.project, key), { path: `/v1/strategies/${seg(key)}`, schema: getStrategiesByKeyResponse }),
  versions: (scope: Scope, key: string, filter: Query = {}) =>
    getQuery(scope, strategiesKeys.versions(scope.project, key, filter), {
      path: `/v1/strategies/${seg(key)}/versions`,
      schema: StrategyVersionsPage,
      query: { ...filter },
    }),
  proposals: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, strategiesKeys.proposals(scope.project, filter), {
      path: "/v1/strategies/proposals",
      schema: StrategyProposalsPage,
      query: { ...filter },
    }),
  proposal: (scope: Scope, id: string) =>
    getQuery(scope, strategiesKeys.proposal(scope.project, id), { path: `/v1/strategies/proposals/${seg(id)}`, schema: getStrategiesProposalsByIdResponse }),
};

export const useStrategies = (filter?: Query) => useQuery(strategiesQueries.list(useScope(), filter));
export const useStrategy = (key: string) => useQuery(strategiesQueries.detail(useScope(), key));
export const useStrategyVersions = (key: string, filter?: Query) => useQuery(strategiesQueries.versions(useScope(), key, filter));
export const useStrategyProposals = (filter?: Query) => useQuery(strategiesQueries.proposals(useScope(), filter));
export const useStrategyProposal = (id: string) => useQuery(strategiesQueries.proposal(useScope(), id));

export const useCreateStrategy = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/strategies",
    body: (vars: Json) => vars,
    response: postStrategiesResponse,
    idempotent: true,
    invalidate: (project) => [strategiesKeys.list(project)],
  });

/** Saves a strategy; every save is a new version. */
export const useSaveStrategy = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { key: string; body: z.input<typeof putStrategiesByKeyBody> }) => `/v1/strategies/${seg(vars.key)}`,
    body: (vars) => vars.body,
    request: putStrategiesByKeyBody,
    response: putStrategiesByKeyResponse,
    invalidate: (project, vars) => [strategiesKeys.detail(project, vars.key), strategiesKeys.versions(project, vars.key), strategiesKeys.list(project)],
  });

export const useDeleteStrategy = () =>
  useDeleteMutation({
    path: (vars: { key: string }) => `/v1/strategies/${seg(vars.key)}`,
    invalidate: (project, vars) => [strategiesKeys.list(project), strategiesKeys.detail(project, vars.key)],
  });

export const useCreateStrategyProposal = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/strategies/proposals",
    body: (vars: z.input<typeof postStrategiesProposalsBody>) => vars,
    request: postStrategiesProposalsBody,
    response: postStrategiesProposalsResponse,
    idempotent: true,
    invalidate: (project) => [strategiesKeys.proposals(project)],
  });

export const useDecideStrategyProposal = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postStrategiesProposalsByIdBody> }) => `/v1/strategies/proposals/${seg(vars.id)}`,
    body: (vars) => vars.body,
    request: postStrategiesProposalsByIdBody,
    response: postStrategiesProposalsByIdResponse,
    invalidate: (project, vars) => [strategiesKeys.proposal(project, vars.id), strategiesKeys.proposals(project), strategiesKeys.list(project)],
  });
