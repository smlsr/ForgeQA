import {
  getTicketsByRefGateResponse,
  getTicketsByRefResponse,
  getTicketsResponse,
  postTicketsBody,
  postTicketsByRefLinkJiraBody,
  postTicketsByRefLinkJiraResponse,
  postTicketsResponse,
  putTicketsByRefBody,
  putTicketsByRefResponse,
} from "@forge-qa/contracts/tickets";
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

export const ticketsKeys = {
  all: (project: string) => [project, "tickets"] as const,
  list: (project: string, filter: Query = {}) => [project, "tickets", "list", filter] as const,
  detail: (project: string, ref: string) => [project, "tickets", "detail", ref] as const,
  gate: (project: string, ref: string) => [project, "tickets", "gate", ref] as const,
};

const TicketsPage = withCursor(getTicketsResponse);

export const ticketsQueries = {
  list: (scope: Scope, filter: Query = {}) =>
    getQuery(scope, ticketsKeys.list(scope.project, filter), {
      path: "/v1/tickets",
      schema: TicketsPage,
      query: { ...filter },
    }),
  detail: (scope: Scope, ref: string) =>
    getQuery(scope, ticketsKeys.detail(scope.project, ref), { path: `/v1/tickets/${seg(ref)}`, schema: getTicketsByRefResponse }),
  gate: (scope: Scope, ref: string) =>
    getQuery(scope, ticketsKeys.gate(scope.project, ref), { path: `/v1/tickets/${seg(ref)}/gate`, schema: getTicketsByRefGateResponse }),
};

/** Tickets of the project. */
export const useTickets = (filter?: Query) => useQuery(ticketsQueries.list(useScope(), filter));
export const useTicket = (ref: string) => useQuery(ticketsQueries.detail(useScope(), ref));
/** Readiness gate result of a ticket. */
export const useTicketGate = (ref: string) => useQuery(ticketsQueries.gate(useScope(), ref));

/** Loads a ticket from pasted text, a file or an API payload. */
export const useCreateTicket = () =>
  useApiMutation({
    method: "POST",
    path: () => "/v1/tickets",
    body: (vars: z.input<typeof postTicketsBody>) => vars,
    request: postTicketsBody,
    response: postTicketsResponse,
    idempotent: true,
    invalidate: (project) => [ticketsKeys.list(project), dashboardKeys.summary(project)],
  });

export const useUpdateTicket = () =>
  useApiMutation({
    method: "PUT",
    path: (vars: { ref: string; body: z.input<typeof putTicketsByRefBody> }) => `/v1/tickets/${seg(vars.ref)}`,
    body: (vars) => vars.body,
    request: putTicketsByRefBody,
    response: putTicketsByRefResponse,
    invalidate: (project, vars) => [ticketsKeys.detail(project, vars.ref), ticketsKeys.gate(project, vars.ref), ticketsKeys.list(project)],
  });

export const useLinkJira = () =>
  useApiMutation({
    method: "POST",
    path: (vars: { ref: string; body: z.input<typeof postTicketsByRefLinkJiraBody> }) => `/v1/tickets/${seg(vars.ref)}/link-jira`,
    body: (vars) => vars.body,
    request: postTicketsByRefLinkJiraBody,
    response: postTicketsByRefLinkJiraResponse,
    invalidate: (project, vars) => [ticketsKeys.detail(project, vars.ref), ticketsKeys.list(project)],
  });
