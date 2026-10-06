import { getQueueWorkResponse } from "@forge-qa/contracts/queue";
import { useQuery } from "@tanstack/react-query";
import { getQuery, useScope, type Scope } from "./dashboard";

export interface WorkQueueFilter {
  status?: string;
  limit?: number;
  cursor?: string;
}

export const queueKeys = {
  all: (project: string) => [project, "queue"] as const,
  work: (project: string, filter: WorkQueueFilter = {}) => [project, "queue", "work", filter] as const,
};

export const queueQueries = {
  work: (scope: Scope, filter: WorkQueueFilter = {}) =>
    getQuery(scope, queueKeys.work(scope.project, filter), {
      path: "/v1/queue/work",
      schema: getQueueWorkResponse,
      query: { ...filter },
    }),
};

/** The work queue: runs and tickets waiting for the pipeline or for a person. */
export const useWorkQueue = (filter?: WorkQueueFilter) => useQuery(queueQueries.work(useScope(), filter));
