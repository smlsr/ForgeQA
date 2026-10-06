import { getDashboardResponse } from "@forge-qa/contracts/dashboard";
import { CursorSchema } from "@forge-qa/contracts/pagination";
import { parse, type ContractError } from "@forge-qa/contracts/parse";
import type { ApiError, HttpClient, Parser, QueryValue, RequestOptions } from "@forge-qa/platform/http";
import { useHttp, useSession } from "@forge-qa/platform/react";
import { error as reportError, routeTemplate } from "@forge-qa/platform/telemetry";
import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from "@tanstack/react-query";
import { z, type ZodType } from "zod";

/**
 * Shared plumbing of every `src/api/<resource>.ts` file, and the dashboard resource itself.
 *
 * Every other api file imports from here; this file imports no other api file. It owns four rules:
 * keys start with the project id, responses are parsed with `@forge-qa/contracts`, a response that
 * breaks its schema becomes a `ContractFailure` reported to telemetry once, and a mutation names
 * the keys it invalidates.
 */

export type Key = readonly unknown[];
export type Query = Record<string, QueryValue>;

/** A JSON object body for operations whose contract leaves the body open. */
export type Json = Record<string, unknown>;

/** A contract mismatch plus the request that produced it. `kind` is always `"Contract"`. */
export interface ContractFailure extends ContractError {
  method: string;
  path: string;
}

/** What a failed query or mutation carries: a transport error or a contract mismatch. */
export type Failure = ApiError | ContractFailure;

export function isContractFailure(failure: unknown): failure is ContractFailure {
  return typeof failure === "object" && failure !== null && (failure as { kind?: unknown }).kind === "Contract";
}

/** Project id used in keys while no project is selected; queries are disabled then. */
export const NO_PROJECT = "no-project";

export interface Scope {
  http: HttpClient;
  /** Selected project id, or `NO_PROJECT`. Always the first element of every key. */
  project: string;
  /** False while signed out or before a project is chosen; query builders disable themselves. */
  ready: boolean;
}

/** The HTTP client and the selected project, for query builders and mutation hooks. */
export function useScope(): Scope {
  const http = useHttp();
  const { projectId } = useSession();
  return { http, project: projectId ?? NO_PROJECT, ready: projectId !== null };
}

/** Encodes one path segment so an id can never add a slash or a query string. */
export const seg = (value: string): string => encodeURIComponent(value);

/** An Edit of one record: its id plus the body to send. */
export interface ById<Body> {
  id: string;
  body: Body;
}

const RAW: Parser<unknown> = { parse: (input) => input };

function contractFailure(error: ContractError, request: { method: string; path: string }): ContractFailure {
  return { ...error, method: request.method, path: request.path };
}

function reportContract(failure: ContractFailure): void {
  const route = routeTemplate(failure.path);
  const reported = new Error(`${failure.method} ${route}: ${failure.message}`);
  reported.name = "ContractError";
  reportError(reported, { "http.request.method": failure.method, "http.route": route });
}

/**
 * Parses `value` with a contract schema. A mismatch is reported to telemetry once and thrown as a
 * `ContractFailure` naming every offending path, so no caller receives unparsed data.
 */
export function decode<S extends ZodType>(
  schema: S,
  value: unknown,
  request: { method: string; path: string },
): z.output<S> {
  const parsed = parse(schema, value);
  if (parsed.ok) return parsed.value;
  const failure = contractFailure(parsed.error, request);
  reportContract(failure);
  throw failure;
}

const CursorField = z.object({ nextCursor: CursorSchema.nullish() });

/**
 * Keeps `nextCursor` on a list answer. The generated list schemas only name `items`, and Zod drops
 * the keys a schema does not name, so a page without this wrapper could never ask for the next one.
 */
export const withCursor = <S extends ZodType>(schema: S) => schema.and(CursorField);

export interface GetSpec<S extends ZodType> {
  path: string;
  schema: S;
  query?: Query;
}

/** GET a JSON resource and parse it. Throws `Failure`. */
export async function fetchContract<S extends ZodType>(
  scope: Scope,
  spec: GetSpec<S> & { signal?: AbortSignal },
): Promise<z.output<S>> {
  const options: RequestOptions = {};
  if (spec.query !== undefined) options.query = spec.query;
  if (spec.signal !== undefined) options.signal = spec.signal;
  const sent = await scope.http.get(spec.path, RAW, options);
  if (!sent.ok) throw sent.error;
  return decode(spec.schema, sent.value, { method: "GET", path: spec.path });
}

/** Contract mismatches and 4xx answers are final; a dropped connection or a 5xx gets one more try. */
export function shouldRetry(count: number, failure: Failure): boolean {
  if (isContractFailure(failure)) return false;
  return (failure.kind === "Network" || failure.kind === "Server") && count < 1;
}

/** `queryOptions` for one GET. Disabled until a project is selected. */
export function getQuery<S extends ZodType>(scope: Scope, key: Key, spec: GetSpec<S>) {
  return queryOptions<z.output<S>, Failure, z.output<S>, Key>({
    queryKey: key,
    queryFn: ({ signal }) => fetchContract(scope, { ...spec, signal }),
    enabled: scope.ready,
    retry: shouldRetry,
  });
}

function cursorOf(page: unknown): string | undefined {
  const next = (page as { nextCursor?: unknown } | null | undefined)?.nextCursor;
  return typeof next === "string" && next.length > 0 ? next : undefined;
}

/** `infiniteQueryOptions` for a cursor-paginated list (`{items, nextCursor}`). */
export function pagedQuery<S extends ZodType>(scope: Scope, key: Key, spec: GetSpec<S>) {
  return infiniteQueryOptions({
    queryKey: key,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }): Promise<z.output<S>> =>
      fetchContract(scope, {
        path: spec.path,
        schema: spec.schema,
        query: { ...spec.query, cursor: pageParam },
        signal,
      }),
    getNextPageParam: (last: z.output<S>) => cursorOf(last),
    enabled: scope.ready,
    retry: shouldRetry,
  });
}

export interface MutationSpec<V, S extends ZodType> {
  method: "POST" | "PUT" | "PATCH";
  path: (vars: V) => string;
  /** The JSON body; omit for a bodiless POST. */
  body?: (vars: V) => unknown;
  /** Contract schema of the body; a body that breaks it is never sent. */
  request?: ZodType;
  /** Contract schema of the answer. */
  response: S;
  /** Sends a fresh `Idempotency-Key`. Set on every call that creates something. */
  idempotent?: boolean;
  /** The keys to invalidate once the call succeeded. */
  invalidate: (project: string, vars: V, result: z.output<S>) => readonly Key[];
}

export interface DeleteSpec<V> {
  path: (vars: V) => string;
  invalidate: (project: string, vars: V) => readonly Key[];
}

/** Invalidates every key in the list and resolves once the active queries have refetched. */
export async function invalidateAll(client: QueryClient, keys: readonly Key[]): Promise<void> {
  await Promise.all(keys.map((queryKey) => client.invalidateQueries({ queryKey })));
}

async function sendJson<V, S extends ZodType>(scope: Scope, spec: MutationSpec<V, S>, vars: V): Promise<z.output<S>> {
  const path = spec.path(vars);
  let body = spec.body?.(vars);
  if (spec.request !== undefined) {
    const checked = parse(spec.request, body);
    if (!checked.ok) {
      const failure = contractFailure(checked.error, { method: spec.method, path });
      reportContract(failure);
      throw failure;
    }
    body = checked.value;
  }
  const options: RequestOptions = {};
  if (spec.idempotent === true) options.idempotencyKey = true;
  const send = spec.method === "POST" ? scope.http.post : spec.method === "PUT" ? scope.http.put : scope.http.patch;
  const sent = await send(path, RAW, body, options);
  if (!sent.ok) throw sent.error;
  return decode(spec.response, sent.value, { method: spec.method, path });
}

/** A POST, PUT or PATCH mutation whose answer is parsed with a contract schema. */
export function useApiMutation<V, S extends ZodType>(spec: MutationSpec<V, S>) {
  const scope = useScope();
  const client = useQueryClient();
  return useMutation<z.output<S>, Failure, V>({
    mutationFn: (vars) => sendJson(scope, spec, vars),
    onSuccess: (result, vars) => invalidateAll(client, spec.invalidate(scope.project, vars, result)),
  });
}

/** A DELETE mutation. */
export function useDeleteMutation<V>(spec: DeleteSpec<V>) {
  const scope = useScope();
  const client = useQueryClient();
  return useMutation<void, Failure, V>({
    mutationFn: async (vars) => {
      const sent = await scope.http.delete(spec.path(vars));
      if (!sent.ok) throw sent.error;
    },
    onSuccess: (_result, vars) => invalidateAll(client, spec.invalidate(scope.project, vars)),
  });
}

export const dashboardKeys = {
  all: (project: string) => [project, "dashboard"] as const,
  summary: (project: string) => [project, "dashboard", "summary"] as const,
};

export const dashboardQueries = {
  summary: (scope: Scope) =>
    getQuery(scope, dashboardKeys.summary(scope.project), { path: "/v1/dashboard", schema: getDashboardResponse }),
};

/** Project health counters: in-flight runs, manual queue, approvals, spend. */
export const useDashboard = () => useQuery(dashboardQueries.summary(useScope()));
