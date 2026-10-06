import {
  getSchedulesResponse,
  postSchedulesBody,
  postSchedulesResponse,
  putSchedulesByIdResponse,
} from "@forge-qa/contracts/schedules";
import { useQuery } from "@tanstack/react-query";
import type { z } from "zod";
import {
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

export const schedulesKeys = {
  all: (project: string) => [project, "schedules"] as const,
  list: (project: string, filter: Query = {}) => [project, "schedules", "list", filter] as const,
};

const SchedulesPage = withCursor(getSchedulesResponse);

export const schedulesQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, schedulesKeys.list(scope.project, filter), {
      path: "/v1/schedules",
      schema: SchedulesPage,
      query: { ...filter },
    }),
};

export const useSchedules = (filter?: Query) => useQuery(schedulesQueries.list(useScope(), filter));

export const useCreateSchedule = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/schedules",
    body: (vars: z.input<typeof postSchedulesBody>) => vars,
    request: postSchedulesBody,
    response: postSchedulesResponse,
    idempotent: true,
    invalidate: (project) => [schedulesKeys.list(project)],
  });

export const useUpdateSchedule = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/schedules/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putSchedulesByIdResponse,
    invalidate: (project) => [schedulesKeys.list(project)],
  });

export const useDeleteSchedule = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/schedules/${seg(vars.id)}`,
    invalidate: (project) => [schedulesKeys.list(project)],
  });
