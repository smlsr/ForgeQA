import { createAuth, webSessionAdapter, type Auth } from "@forge-qa/platform/auth";
import { createHttpClient, type HttpClient } from "@forge-qa/platform/http";
import { AuthProvider, HttpClientProvider } from "@forge-qa/platform/react";
import { QueryClient, QueryClientProvider, type UseMutationResult, type UseQueryResult } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor, type RenderHookResult } from "@testing-library/react";
import { afterEach, expect, vi } from "vitest";
import type { Failure, Key } from "../dashboard";

(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

afterEach(() => {
  cleanup();
});

export const BASE_URL = "http://qa.test";
/** Administrator of tenant t1 in fixtures/data/tokens.json: reaches p-hos and p-loom. */
export const ADMIN_TOKEN = "tok-t1-admin";
export const PROJECT = "p-hos";
export const OTHER_PROJECT = "p-loom";

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false } },
  });
}

export interface RenderOptions {
  project?: string | null;
  token?: string;
  client?: QueryClient;
}

export interface ApiView<T> extends RenderHookResult<T, unknown> {
  client: QueryClient;
  auth: Auth;
  http: HttpClient;
}

/**
 * Renders a hook the way the console shell will: an auth session with a selected project, the
 * HTTP client (talking to MSW), and a TanStack Query client.
 */
export async function renderApi<T>(hook: () => T, options: RenderOptions = {}): Promise<ApiView<T>> {
  const auth = createAuth({ storage: webSessionAdapter({ storage: null }) });
  await auth.setToken({ token: options.token ?? ADMIN_TOKEN }, options.project === undefined ? PROJECT : options.project);
  const http = createHttpClient({
    fetch: (input, init) => globalThis.fetch(input, init),
    baseUrl: BASE_URL,
    getToken: () => auth.getToken(),
    getProject: () => auth.getProjectId(),
  });
  const client = options.client ?? createQueryClient();
  const view = renderHook(hook, {
    wrapper: ({ children }) => (
      <AuthProvider auth={auth}>
        <HttpClientProvider client={http}>
          <QueryClientProvider client={client}>{children}</QueryClientProvider>
        </HttpClientProvider>
      </AuthProvider>
    ),
  });
  return Object.assign(view, { client, auth, http });
}

/** Runs a query hook to success and returns its data. */
export async function queryData<T>(use: () => UseQueryResult<T, Failure>, options?: RenderOptions): Promise<T> {
  const view = await renderApi(use, options);
  await waitFor(() => {
    expect(view.result.current.isSuccess).toBe(true);
  });
  return view.result.current.data as T;
}

/** Runs a query hook until it fails and returns the failure. */
export async function queryFailure<T>(use: () => UseQueryResult<T, Failure>, options?: RenderOptions): Promise<Failure> {
  const view = await renderApi(use, options);
  await waitFor(() => {
    expect(view.result.current.isError).toBe(true);
  });
  return view.result.current.error as Failure;
}

export interface MutationRun<R> {
  result: R;
  /** Every key passed to `invalidateQueries`, in order. */
  invalidated: Key[];
  client: QueryClient;
}

/** Runs a mutation hook once and records the keys it invalidated (a spy on the QueryClient). */
export async function runMutation<V, R>(
  use: () => UseMutationResult<R, Failure, V>,
  vars: NoInfer<V>,
  options: RenderOptions = {},
): Promise<MutationRun<R>> {
  const client = options.client ?? createQueryClient();
  const spy = vi.spyOn(client, "invalidateQueries");
  const view = await renderApi(use, { ...options, client });
  let result: R | undefined;
  await act(async () => {
    result = await view.result.current.mutateAsync(vars);
  });
  const invalidated = spy.mock.calls.map(([filters]) => filters?.queryKey as Key);
  return { result: result as R, invalidated, client };
}

/** AC-4: every key factory starts with the project id, then the resource name, and differs per project. */
export function expectProjectScoped(keys: object, resource: string): void {
  const factories = Object.entries(keys) as [string, (...args: string[]) => Key][];
  expect(factories.length).toBeGreaterThan(0);
  for (const [name, factory] of factories) {
    const hos = factory(PROJECT, "a", "b");
    const loom = factory(OTHER_PROJECT, "a", "b");
    expect(hos[0], `${resource}Keys.${name}`).toBe(PROJECT);
    expect(hos[1], `${resource}Keys.${name}`).toBe(resource);
    expect(loom[0], `${resource}Keys.${name}`).toBe(OTHER_PROJECT);
    expect(hos, `${resource}Keys.${name}`).not.toEqual(loom);
  }
}
