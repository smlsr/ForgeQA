import { getRepoTreeResponse, postRepoProposeBody, postRepoProposeResponse } from "@forge-qa/contracts/repo";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  getQuery,
  type Query,
  type Scope,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";

export const repoKeys = {
  all: (project: string) => [project, "repo"] as const,
  tree: (project: string, filter: Query = {}) => [project, "repo", "tree", filter] as const,
};

const RepoTreePage = withCursor(getRepoTreeResponse);

export const repoQueries = {
  tree: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, repoKeys.tree(scope.project, filter), {
      path: "/v1/repo/tree",
      schema: RepoTreePage,
      query: { ...filter },
    }),
};

/** Files of the QA repository. Filter: path. */
export const useRepoTree = (filter?: Query) => useQuery(repoQueries.tree(useScope(), filter));

/** Proposes a patch as a pull request. */
export const useProposeRepoChange = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/repo/propose",
    body: (vars: z.input<typeof postRepoProposeBody>) => vars,
    request: postRepoProposeBody,
    response: postRepoProposeResponse,
    idempotent: true,
    invalidate: (project) => [repoKeys.tree(project)],
  });
