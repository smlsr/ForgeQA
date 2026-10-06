import { getQueueWorkResponse } from "@forge-qa/contracts/queue";
import { useQuery } from "@tanstack/react-query";
import { getQuery, useScope, withCursor, type Query, type Scope } from "./dashboard";

export const queueKeys = {
  all: (project: string) => [project, "queue"] as const,
  work: (project: string, filter: Query = {}) => [project, "queue", "work", filter] as const,
};

const WorkPage = withCursor(getQueueWorkResponse);

export const queueQueries = {
  work: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, queueKeys.work(scope.project, filter), {
      path: "/v1/queue/work",
      schema: WorkPage,
      query: { ...filter },
    }),
};

/** The work queue: runs and tickets waiting for the pipeline or for a person. Filters: state, limit, cursor. */
export const useWorkQueue = (filter?: Query) => useQuery(queueQueries.work(useScope(), filter));
