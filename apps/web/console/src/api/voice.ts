import {
  getVoiceArtifactSourcesResponse,
  getVoiceRoutesResponse,
  getVoiceScenariosByIdReplayResponse,
  getVoiceScenariosByIdResponse,
  getVoiceScenariosResponse,
  postVoiceArtifactSourcesResponse,
  postVoiceRouteRequestsResponse,
  postVoiceRoutesResponse,
  postVoiceScenariosBody,
  postVoiceScenariosByIdCompileResponse,
  postVoiceScenariosByIdPromoteResponse,
  postVoiceScenariosByIdRunResponse,
  postVoiceScenariosResponse,
  putVoiceRoutesByDestResponse,
  putVoiceScenariosByIdResponse,
} from "@forge-qa/contracts/voice";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  dashboardKeys,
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
import { runsKeys } from "./runs";

export const voiceKeys = {
  all: (project: string) => [project, "voice"] as const,
  scenarios: (project: string, filter: Query = {}) => [project, "voice", "scenarios", filter] as const,
  scenario: (project: string, id: string) => [project, "voice", "scenario", id] as const,
  replay: (project: string, id: string) => [project, "voice", "replay", id] as const,
  routes: (project: string, filter: Query = {}) => [project, "voice", "routes", filter] as const,
  artifactSources: (project: string, filter: Query = {}) => [project, "voice", "artifactSources", filter] as const,
};

const VoiceScenariosPage = withCursor(getVoiceScenariosResponse);
const VoiceRoutesPage = withCursor(getVoiceRoutesResponse);
const VoiceArtifactSourcesPage = withCursor(getVoiceArtifactSourcesResponse);

export const voiceQueries = {
  scenarios: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, voiceKeys.scenarios(scope.project, filter), {
      path: "/v1/voice/scenarios",
      schema: VoiceScenariosPage,
      query: { ...filter },
    }),
  scenario: (scope: Scope, id: string) =>
    getQuery(scope, voiceKeys.scenario(scope.project, id), { path: `/v1/voice/scenarios/${seg(id)}`, schema: getVoiceScenariosByIdResponse }),
  replay: (scope: Scope, id: string) =>
    getQuery(scope, voiceKeys.replay(scope.project, id), { path: `/v1/voice/scenarios/${seg(id)}/replay`, schema: getVoiceScenariosByIdReplayResponse }),
  routes: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, voiceKeys.routes(scope.project, filter), {
      path: "/v1/voice/routes",
      schema: VoiceRoutesPage,
      query: { ...filter },
    }),
  artifactSources: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, voiceKeys.artifactSources(scope.project, filter), {
      path: "/v1/voice/artifact-sources",
      schema: VoiceArtifactSourcesPage,
      query: { ...filter },
    }),
};

export const useVoiceScenarios = (filter?: Query) => useQuery(voiceQueries.scenarios(useScope(), filter));
export const useVoiceScenario = (id: string) => useQuery(voiceQueries.scenario(useScope(), id));
/** Transcript of the last run of a scenario. */
export const useVoiceReplay = (id: string) => useQuery(voiceQueries.replay(useScope(), id));
export const useVoiceRoutes = (filter?: Query) => useQuery(voiceQueries.routes(useScope(), filter));
export const useVoiceArtifactSources = (filter?: Query) => useQuery(voiceQueries.artifactSources(useScope(), filter));

export const useCreateVoiceScenario = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/voice/scenarios",
    body: (vars: z.input<typeof postVoiceScenariosBody>) => vars,
    request: postVoiceScenariosBody,
    response: postVoiceScenariosResponse,
    idempotent: true,
    invalidate: (project) => [voiceKeys.scenarios(project)],
  });

export const useUpdateVoiceScenario = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/voice/scenarios/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putVoiceScenariosByIdResponse,
    invalidate: (project, vars) => [voiceKeys.scenario(project, vars.id), voiceKeys.scenarios(project), voiceKeys.replay(project, vars.id)],
  });

export const useDeleteVoiceScenario = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/voice/scenarios/${seg(vars.id)}`,
    invalidate: (project, vars) => [voiceKeys.scenarios(project), voiceKeys.scenario(project, vars.id)],
  });

/** Compiles the scenario and lints it. */
export const useCompileVoiceScenario = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/voice/scenarios/${seg(vars.id)}/compile`,
    response: postVoiceScenariosByIdCompileResponse,
    invalidate: (project, vars) => [voiceKeys.scenario(project, vars.id)],
  });

export const useRunVoiceScenario = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/voice/scenarios/${seg(vars.id)}/run`,
    response: postVoiceScenariosByIdRunResponse,
    idempotent: true,
    invalidate: (project, vars) => [voiceKeys.scenario(project, vars.id), voiceKeys.replay(project, vars.id), runsKeys.all(project), dashboardKeys.summary(project)],
  });

/** Promotes a scenario into the library. */
export const usePromoteVoiceScenario = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/voice/scenarios/${seg(vars.id)}/promote`,
    response: postVoiceScenariosByIdPromoteResponse,
    idempotent: true,
    invalidate: (project, vars) => [voiceKeys.scenario(project, vars.id), voiceKeys.scenarios(project)],
  });

export const useCreateVoiceRoute = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/voice/routes",
    body: (vars: Json) => vars,
    response: postVoiceRoutesResponse,
    idempotent: true,
    invalidate: (project) => [voiceKeys.routes(project)],
  });

export const useUpdateVoiceRoute = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { dest: string; body: Json }) => `/v1/voice/routes/${seg(vars.dest)}`,
    body: (vars) => vars.body,
    response: putVoiceRoutesByDestResponse,
    invalidate: (project) => [voiceKeys.routes(project)],
  });

export const useCreateVoiceArtifactSource = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/voice/artifact-sources",
    body: (vars: Json) => vars,
    response: postVoiceArtifactSourcesResponse,
    idempotent: true,
    invalidate: (project) => [voiceKeys.artifactSources(project)],
  });

/** Asks an administrator for a new test number. */
export const useRequestVoiceRoute = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/voice/route-requests",
    body: (vars: Json) => vars,
    response: postVoiceRouteRequestsResponse,
    idempotent: true,
    invalidate: (project) => [voiceKeys.routes(project)],
  });
