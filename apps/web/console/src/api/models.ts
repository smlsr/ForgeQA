import {
  getModelsRoutesResponse,
  postModelsProbeResponse,
  putModelsRoutesResponse,
} from "@forge-qa/contracts/models";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Json,
  type Scope,
  useApiMutation,
  useScope,
} from "./dashboard";

export const modelsKeys = {
  all: (project: string) => [project, "models"] as const,
  routes: (project: string) => [project, "models", "routes"] as const,
};

export const modelsQueries = {
  routes: (scope: Scope) =>
    getQuery(scope, modelsKeys.routes(scope.project), { path: "/v1/models/routes", schema: getModelsRoutesResponse }),
};

/** Which model serves which pipeline task. */
export const useModelRoutes = () => useQuery(modelsQueries.routes(useScope()));

export const useSaveModelRoutes = () =>
  useApiMutation({
    method: "PUT",
    path: () => "/v1/models/routes",
    body: (vars: Json) => vars,
    response: putModelsRoutesResponse,
    invalidate: (project) => [modelsKeys.routes(project)],
  });

/** Calls the model once; changes no cache. */
export const useProbeModel = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/models/probe",
    body: (vars: Json) => vars,
    response: postModelsProbeResponse,
    invalidate: () => [],
  });
