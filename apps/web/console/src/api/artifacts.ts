import { getRunsByIdArtifactsResponse } from "@forge-qa/contracts/runs";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Query,
  type Scope,
  seg,
  useScope,
  withCursor,
} from "./dashboard";

export const artifactsKeys = {
  all: (project: string) => [project, "artifacts"] as const,
  byRun: (project: string, id: string, filter: Query = {}) => [project, "artifacts", "byRun", id, filter] as const,
};

const RunArtifactsPage = withCursor(getRunsByIdArtifactsResponse);

/** URL path of one artifact. The answer is a file, so pages link to it instead of fetching it as JSON. */
export const artifactPath = (id: string) => `/v1/artifacts/${seg(id)}`;

export const artifactsQueries = {
  byRun: (scope: Scope, id: string, filter: Query = {}) =>
    getQuery(scope, artifactsKeys.byRun(scope.project, id, filter), {
      path: `/v1/runs/${seg(id)}/artifacts`,
      schema: RunArtifactsPage,
      query: { ...filter },
    }),
};

/** Artifact index rows of a run. */
export const useRunArtifacts = (id: string, filter?: Query) => useQuery(artifactsQueries.byRun(useScope(), id, filter));
