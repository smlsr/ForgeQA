import {
  getQueueManualByIdEvidenceByEvidenceIdResponse,
  getQueueManualByIdEvidenceResponse,
  getQueueManualByIdResponse,
  getQueueManualResponse,
  postQueueManualByIdAcceptBody,
  postQueueManualByIdAcceptResponse,
  postQueueManualByIdRejectBody,
  postQueueManualByIdRejectResponse,
  postQueueManualByIdSubmitBody,
  postQueueManualByIdSubmitResponse,
  postQueueManualStartBody,
  postQueueManualStartResponse,
  putQueueManualByIdAcsBody,
  putQueueManualByIdAcsResponse,
} from "@forge-qa/contracts/manual";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
  dashboardKeys,
  getQuery,
  seg,
  useApiMutation,
  useDeleteMutation,
  useScope,
  withCursor,
  type ById,
  type Scope,
} from "./dashboard";
import { queueKeys } from "./queue";

export interface InboxFilter {
  state?: string;
  limit?: number;
}

export const manualKeys = {
  all: (project: string) => [project, "manual"] as const,
  inbox: (project: string, filter: InboxFilter = {}) => [project, "manual", "inbox", filter] as const,
  review: (project: string, id: string) => [project, "manual", "review", id] as const,
  evidence: (project: string, id: string) => [project, "manual", "evidence", id] as const,
  evidenceItem: (project: string, id: string, evidenceId: string) =>
    [project, "manual", "evidence", id, evidenceId] as const,
};

const itemPath = (id: string, tail = "") => `/v1/queue/manual/${seg(id)}${tail}`;

const InboxPage = withCursor(getQueueManualResponse);

export const manualQueries = {
  inbox: (scope: Scope, filter: InboxFilter = {}) =>
    getQuery(scope, manualKeys.inbox(scope.project, filter), {
      path: "/v1/queue/manual",
      schema: InboxPage,
      query: { ...filter },
    }),
  review: (scope: Scope, id: string) =>
    getQuery(scope, manualKeys.review(scope.project, id), { path: itemPath(id), schema: getQueueManualByIdResponse }),
  evidence: (scope: Scope, id: string) =>
    getQuery(scope, manualKeys.evidence(scope.project, id), {
      path: itemPath(id, "/evidence"),
      schema: getQueueManualByIdEvidenceResponse,
    }),
  evidenceItem: (scope: Scope, id: string, evidenceId: string) =>
    getQuery(scope, manualKeys.evidenceItem(scope.project, id, evidenceId), {
      path: itemPath(id, `/evidence/${seg(evidenceId)}`),
      schema: getQueueManualByIdEvidenceByEvidenceIdResponse,
    }),
};

/** Manual QA inbox: items waiting for a person, with their SLA. */
export const useManualInbox = (filter?: InboxFilter) => useQuery(manualQueries.inbox(useScope(), filter));
export const useManualReview = (id: string) => useQuery(manualQueries.review(useScope(), id));
export const useManualEvidence = (id: string) => useQuery(manualQueries.evidence(useScope(), id));
export const useManualEvidenceItem = (id: string, evidenceId: string) =>
  useQuery(manualQueries.evidenceItem(useScope(), id, evidenceId));

/** Starts a manual review for a ticket. */
export const useStartManualReview = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/queue/manual/start",
    body: (vars: z.input<typeof postQueueManualStartBody>) => vars,
    request: postQueueManualStartBody,
    response: postQueueManualStartResponse,
    idempotent: true,
    invalidate: (project) => [manualKeys.inbox(project), dashboardKeys.summary(project), queueKeys.all(project)],
  });

/** Saves the per-AC marks of a review (pass, fail, risk, blocked, na). */
export const useSaveMarks = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: ById<z.input<typeof putQueueManualByIdAcsBody>>) => itemPath(vars.id, "/acs"),
    body: (vars) => vars.body,
    request: putQueueManualByIdAcsBody,
    response: putQueueManualByIdAcsResponse,
    invalidate: (project, vars) => [manualKeys.review(project, vars.id)],
  });

const settled = (project: string, id: string) =>
  [
    manualKeys.inbox(project),
    manualKeys.review(project, id),
    dashboardKeys.summary(project),
    queueKeys.all(project),
  ] as const;

/** Submits the review. The inbox, the review and the dashboard counters are refreshed. */
export const useSubmitReview = () =>
  useApiMutation({
    method: "POST",
    path: (vars: ById<z.input<typeof postQueueManualByIdSubmitBody>>) => itemPath(vars.id, "/submit"),
    body: (vars) => vars.body,
    request: postQueueManualByIdSubmitBody,
    response: postQueueManualByIdSubmitResponse,
    invalidate: (project, vars) => settled(project, vars.id),
  });

export const useAcceptManualItem = () =>
  useApiMutation({
    method: "POST",
    path: (vars: ById<z.input<typeof postQueueManualByIdAcceptBody>>) => itemPath(vars.id, "/accept"),
    body: (vars) => vars.body,
    request: postQueueManualByIdAcceptBody,
    response: postQueueManualByIdAcceptResponse,
    invalidate: (project, vars) => settled(project, vars.id),
  });

export const useRejectManualItem = () =>
  useApiMutation({
    method: "POST",
    path: (vars: ById<z.input<typeof postQueueManualByIdRejectBody>>) => itemPath(vars.id, "/reject"),
    body: (vars) => vars.body,
    request: postQueueManualByIdRejectBody,
    response: postQueueManualByIdRejectResponse,
    invalidate: (project, vars) => settled(project, vars.id),
  });

export const useDeleteEvidence = () =>
  useDeleteMutation({
    path: (vars: { id: string; evidenceId: string }) => itemPath(vars.id, `/evidence/${seg(vars.evidenceId)}`),
    invalidate: (project, vars) => [manualKeys.evidence(project, vars.id), manualKeys.review(project, vars.id)],
  });
