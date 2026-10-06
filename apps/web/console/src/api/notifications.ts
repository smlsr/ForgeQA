import {
  getNotificationsResponse,
  postNotificationsByIdTestResponse,
  postNotificationsResponse,
  putNotificationsByIdResponse,
} from "@forge-qa/contracts/notifications";
import { useQuery } from "@tanstack/react-query";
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

export const notificationsKeys = {
  all: (project: string) => [project, "notifications"] as const,
  list: (project: string, filter: Query = {}) => [project, "notifications", "list", filter] as const,
};

const NotificationsPage = withCursor(getNotificationsResponse);

export const notificationsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, notificationsKeys.list(scope.project, filter), {
      path: "/v1/notifications",
      schema: NotificationsPage,
      query: { ...filter },
    }),
};

/** Notification channels and their rules. */
export const useNotifications = (filter?: Query) => useQuery(notificationsQueries.list(useScope(), filter));

export const useCreateNotification = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/notifications",
    body: (vars: Json) => vars,
    response: postNotificationsResponse,
    idempotent: true,
    invalidate: (project) => [notificationsKeys.list(project)],
  });

export const useUpdateNotification = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/notifications/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putNotificationsByIdResponse,
    invalidate: (project) => [notificationsKeys.list(project)],
  });

export const useDeleteNotification = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/notifications/${seg(vars.id)}`,
    invalidate: (project) => [notificationsKeys.list(project)],
  });

/** Sends a test message; changes no cache. */
export const useTestNotification = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/notifications/${seg(vars.id)}/test`,
    response: postNotificationsByIdTestResponse,
    invalidate: () => [],
  });
