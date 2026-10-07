import {
  getRegressionPlansByIdResponse,
  getRegressionPlansResponse,
  postRegressionPlansByIdRunResponse,
  postRegressionPlansResponse,
  putRegressionPlansByIdResponse,
} from "@forge-qa/contracts/regression";
import { useQuery } from "@tanstack/react-query";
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

export const regressionKeys = {
  all: (project: string) => [project, "regression"] as const,
  plans: (project: string, filter: Query = {}) => [project, "regression", "plans", filter] as const,
  plan: (project: string, id: string) => [project, "regression", "plan", id] as const,
};

const RegressionPlansPage = withCursor(getRegressionPlansResponse);

export const regressionQueries = {
  plans: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, regressionKeys.plans(scope.project, filter), {
      path: "/v1/regression/plans",
      schema: RegressionPlansPage,
      query: { ...filter },
    }),
  plan: (scope: Scope, id: string) =>
    getQuery(scope, regressionKeys.plan(scope.project, id), { path: `/v1/regression/plans/${seg(id)}`, schema: getRegressionPlansByIdResponse }),
};

export const useRegressionPlans = (filter?: Query) => useQuery(regressionQueries.plans(useScope(), filter));
export const useRegressionPlan = (id: string) => useQuery(regressionQueries.plan(useScope(), id));

export const useCreateRegressionPlan = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/regression/plans",
    body: (vars: Json) => vars,
    response: postRegressionPlansResponse,
    idempotent: true,
    invalidate: (project) => [regressionKeys.plans(project)],
  });

export const useUpdateRegressionPlan = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/regression/plans/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putRegressionPlansByIdResponse,
    invalidate: (project, vars) => [regressionKeys.plan(project, vars.id), regressionKeys.plans(project)],
  });

export const useDeleteRegressionPlan = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/regression/plans/${seg(vars.id)}`,
    invalidate: (project, vars) => [regressionKeys.plans(project), regressionKeys.plan(project, vars.id)],
  });

/** Runs the plan now. */
export const useRunRegressionPlan = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/regression/plans/${seg(vars.id)}/run`,
    response: postRegressionPlansByIdRunResponse,
    idempotent: true,
    invalidate: (project, vars) => [regressionKeys.plan(project, vars.id), runsKeys.all(project), dashboardKeys.summary(project)],
  });
