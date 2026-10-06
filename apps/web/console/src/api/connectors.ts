import {
  getConnectorsResponse,
  postConnectorsByIdProbeResponse,
  postConnectorsResponse,
  putConnectorsByIdResponse,
} from "@forge-qa/contracts/connectors";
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

export const connectorsKeys = {
  all: (project: string) => [project, "connectors"] as const,
  list: (project: string, filter: Query = {}) => [project, "connectors", "list", filter] as const,
};

const ConnectorsPage = withCursor(getConnectorsResponse);

export const connectorsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, connectorsKeys.list(scope.project, filter), {
      path: "/v1/connectors",
      schema: ConnectorsPage,
      query: { ...filter },
    }),
};

/** Integrations (Jira, Bitbucket, GitHub, Slack, voice). */
export const useConnectors = (filter?: Query) => useQuery(connectorsQueries.list(useScope(), filter));

export const useCreateConnector = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/connectors",
    body: (vars: Json) => vars,
    response: postConnectorsResponse,
    idempotent: true,
    invalidate: (project) => [connectorsKeys.list(project)],
  });

export const useUpdateConnector = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { id: string; body: Json }) => `/v1/connectors/${seg(vars.id)}`,
    body: (vars) => vars.body,
    response: putConnectorsByIdResponse,
    invalidate: (project) => [connectorsKeys.list(project)],
  });

export const useDeleteConnector = () =>
  useDeleteMutation({
    path: (vars: { id: string }) => `/v1/connectors/${seg(vars.id)}`,
    invalidate: (project) => [connectorsKeys.list(project)],
  });

/** Tests the connection with the stored credentials. */
export const useProbeConnector = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { id: string }) => `/v1/connectors/${seg(vars.id)}/probe`,
    response: postConnectorsByIdProbeResponse,
    invalidate: (project) => [connectorsKeys.list(project)],
  });
