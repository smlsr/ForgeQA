import {
  getClarificationsResponse,
  postClarificationsByIdAnswersBody,
  postClarificationsByIdAnswersResponse,
} from "@forge-qa/contracts/clarifications";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  dashboardKeys,
  getQuery,
  type Query,
  type Scope,
  seg,
  useApiMutation,
  useScope,
  withCursor,
} from "./dashboard";
import { runsKeys } from "./runs";

export const clarificationsKeys = {
  all: (project: string) => [project, "clarifications"] as const,
  list: (project: string, filter: Query = {}) => [project, "clarifications", "list", filter] as const,
};

const ClarificationsPage = withCursor(getClarificationsResponse);

export const clarificationsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, clarificationsKeys.list(scope.project, filter), {
      path: "/v1/clarifications",
      schema: ClarificationsPage,
      query: { ...filter },
    }),
};

/** Questions the pipeline asked and nobody answered yet. */
export const useClarifications = (filter?: Query) => useQuery(clarificationsQueries.list(useScope(), filter));

/** Answers one question; the parked run resumes. */
export const useAnswerClarification = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postClarificationsByIdAnswersBody> }) => `/v1/clarifications/${seg(vars.id)}/answers`,
    body: (vars) => vars.body,
    request: postClarificationsByIdAnswersBody,
    response: postClarificationsByIdAnswersResponse,
    idempotent: true,
    invalidate: (project) => [clarificationsKeys.list(project), runsKeys.all(project), dashboardKeys.summary(project)],
  });
