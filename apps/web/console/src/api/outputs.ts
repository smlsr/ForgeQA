import { getOutputsByRunIdByKindResponse } from "@forge-qa/contracts/outputs";
import { useQuery } from "@tanstack/react-query";
import {
  getQuery,
  type Scope,
  seg,
  useScope,
} from "./dashboard";

export const outputsKeys = {
  all: (project: string) => [project, "outputs"] as const,
  byKind: (project: string, runId: string, kind: string) => [project, "outputs", "byKind", runId, kind] as const,
};

export const outputsQueries = {
  byKind: (scope: Scope, runId: string, kind: string) =>
    getQuery(scope, outputsKeys.byKind(scope.project, runId, kind), { path: `/v1/outputs/${seg(runId)}/${seg(kind)}`, schema: getOutputsByRunIdByKindResponse }),
};

/** One output of a run (verdict, plan, report) for the preview pane. */
export const useRunOutput = (runId: string, kind: string) => useQuery(outputsQueries.byKind(useScope(), runId, kind));
