import {
  getStepsByIdCommentsResponse,
  getStepsByIdResponse,
  getStepsResponse,
  postStepsByIdAcceptResponse,
  postStepsByIdCommentsBody,
  postStepsByIdCommentsResponse,
  postStepsByIdRejectBody,
  postStepsByIdRejectResponse,
  postStepsByIdReworkBody,
  postStepsByIdReworkResponse,
  putStepsByIdBody,
  putStepsByIdResponse,
} from "@forge-qa/contracts/steps";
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

export const stepsKeys = {
  all: (project: string) => [project, "steps"] as const,
  list: (project: string, filter: Query = {}) => [project, "steps", "list", filter] as const,
  detail: (project: string, id: string) => [project, "steps", "detail", id] as const,
  comments: (project: string, id: string, filter: Query = {}) => [project, "steps", "comments", id, filter] as const,
};

const StepSetsPage = withCursor(getStepsResponse);
const StepCommentsPage = withCursor(getStepsByIdCommentsResponse);

export const stepsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, stepsKeys.list(scope.project, filter), {
      path: "/v1/steps",
      schema: StepSetsPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, id: string) =>
    getQuery(scope, stepsKeys.detail(scope.project, id), { path: `/v1/steps/${seg(id)}`, schema: getStepsByIdResponse }),
  comments: (scope: Scope, id: string, filter: Query = {}) =>
    getQuery(scope, stepsKeys.comments(scope.project, id, filter), {
      path: `/v1/steps/${seg(id)}/comments`,
      schema: StepCommentsPage,
      query: { ...filter },
    }),
};

export const useStepSets = (filter?: Query) => useQuery(stepsQueries.list(useScope(), filter));
export const useStepSet = (id: string) => useQuery(stepsQueries.detail(useScope(), id));
export const useStepComments = (id: string, filter?: Query) => useQuery(stepsQueries.comments(useScope(), id, filter));

/** Saves an edited step list as a new revision. */
export const useSaveStepRevision = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: z.input<typeof putStepsByIdBody> }) => `/v1/steps/${seg(vars.id)}`,
    body: (vars) => vars.body,
    request: putStepsByIdBody,
    response: putStepsByIdResponse,
    invalidate: (project, vars) => [stepsKeys.detail(project, vars.id), stepsKeys.list(project)],
  });

export const useAddStepComment = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postStepsByIdCommentsBody> }) => `/v1/steps/${seg(vars.id)}/comments`,
    body: (vars) => vars.body,
    request: postStepsByIdCommentsBody,
    response: postStepsByIdCommentsResponse,
    idempotent: true,
    invalidate: (project, vars) => [stepsKeys.comments(project, vars.id), stepsKeys.detail(project, vars.id)],
  });

/** Asks the model to rework the steps; the new revision arrives later. */
export const useReworkSteps = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postStepsByIdReworkBody> }) => `/v1/steps/${seg(vars.id)}/rework`,
    body: (vars) => vars.body,
    request: postStepsByIdReworkBody,
    response: postStepsByIdReworkResponse,
    idempotent: true,
    invalidate: (project, vars) => [stepsKeys.detail(project, vars.id), stepsKeys.list(project)],
  });

/** Accepts the steps; the run that waited on them resumes. */
export const useAcceptSteps = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/steps/${seg(vars.id)}/accept`,
    response: postStepsByIdAcceptResponse,
    invalidate: (project, vars) => [stepsKeys.detail(project, vars.id), stepsKeys.list(project), runsKeys.all(project), dashboardKeys.summary(project)],
  });

export const useRejectSteps = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string; body: z.input<typeof postStepsByIdRejectBody> }) => `/v1/steps/${seg(vars.id)}/reject`,
    body: (vars) => vars.body,
    request: postStepsByIdRejectBody,
    response: postStepsByIdRejectResponse,
    invalidate: (project, vars) => [stepsKeys.detail(project, vars.id), stepsKeys.list(project), runsKeys.all(project), dashboardKeys.summary(project)],
  });
