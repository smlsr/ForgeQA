import {
  getScoutByIdResponse,
  postScoutByIdApplyBody,
  postScoutByIdApplyResponse,
  postScoutResponse,
} from "@forge-qa/contracts/scout";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Json,
  type Scope,
  seg,
  useApiMutation,
  useScope,
} from "./dashboard";
import { areasKeys } from "./areas";
import { inventoryKeys } from "./inventory";

export const scoutKeys = {
  all: (project: string) => [project, "scout"] as const,
  result: (project: string, id: string) => [project, "scout", "result", id] as const,
};

export const scoutQueries = {
  result: (scope: Scope, id: string) =>
    getQuery(scope, scoutKeys.result(scope.project, id), { path: `/v1/scout/${seg(id)}`, schema: getScoutByIdResponse }),
};

/** Proposals of one scout run. */
export const useScoutResult = (id: string) => useQuery(scoutQueries.result(useScope(), id));

/** Starts a repository scout. */
export const useStartScout = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/scout",
    body: (vars: Json) => vars,
    response: postScoutResponse,
    idempotent: true,
    invalidate: (project) => [scoutKeys.all(project)],
  });

/** Applies the proposals a person accepted. */
export const useApplyScout = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postScoutByIdApplyBody> }) => `/v1/scout/${seg(vars.id)}/apply`,
    body: (vars) => vars.body,
    request: postScoutByIdApplyBody,
    response: postScoutByIdApplyResponse,
    invalidate: (project, vars) => [scoutKeys.result(project, vars.id), areasKeys.all(project), inventoryKeys.all(project)],
  });
