import { createAuth, webSessionAdapter, type Auth, type SessionStorageAdapter } from "@forge-qa/platform/auth";
import { createHttpClient, type ApiError, type HttpClient, type HttpTelemetry } from "@forge-qa/platform/http";
import { err, ok, type Result } from "@forge-qa/platform/result";
import { listProjectsResponse } from "@forge-qa/contracts/projects";
import type { QueryClient } from "@tanstack/react-query";
import { createQueryClient, resetForProjectSwitch } from "./query-client";

export interface ConsoleSessionOptions {
  baseUrl: string;
  fetch?: typeof fetch;
  storage?: SessionStorageAdapter;
  telemetry?: HttpTelemetry;
  /** Runs after the selected project changed, for analytics. */
  onProjectSwitched?: (projectId: string | null) => void;
}

/** Everything the app shares: the token owner, the HTTP client that reads it, and the cache that follows it. */
export interface ConsoleSession {
  auth: Auth;
  http: HttpClient;
  queryClient: QueryClient;
  /** Signs in with a bearer token after the API accepted it. */
  signInWithBearer: (token: string, signal?: AbortSignal) => Promise<Result<void, ApiError>>;
}

/**
 * `GET /v1/projects` is the cheapest call every role may make, so it doubles as the credential check.
 * The key is the bearer credential: the OpenAPI files define no key-exchange endpoint.
 */
async function verifyCredential(
  credential: string,
  options: Pick<ConsoleSessionOptions, "baseUrl" | "fetch">,
  signal?: AbortSignal,
): Promise<Result<string, ApiError>> {
  const client = createHttpClient({
    fetch: (input, init) => (options.fetch ?? globalThis.fetch)(input, init),
    baseUrl: options.baseUrl,
    getToken: () => credential,
    retry: { retries: 0 },
  });
  const checked = await client.get("/v1/projects", listProjectsResponse, signal === undefined ? {} : { signal });
  return checked.ok ? ok(credential) : err(checked.error);
}

export function createConsoleSession(options: ConsoleSessionOptions): ConsoleSession {
  const queryClient = createQueryClient();
  const baseFetch: typeof fetch = (input, init) => (options.fetch ?? globalThis.fetch)(input, init);
  const storage = options.storage ?? webSessionAdapter();

  const auth: Auth = createAuth({
    storage,
    exchangeApiKey: async (apiKey, signal) => {
      const verified = await verifyCredential(apiKey, options, signal);
      return verified.ok ? ok({ token: verified.value }) : verified;
    },
    onSignOut: () => {
      queryClient.clear();
    },
    onProjectChange: (projectId) => {
      void resetForProjectSwitch(queryClient, projectId);
      options.onProjectSwitched?.(projectId);
    },
  });

  const http = createHttpClient({
    fetch: baseFetch,
    baseUrl: options.baseUrl,
    getToken: () => auth.getToken(),
    getProject: () => auth.getProjectId(),
    onUnauthorized: () => auth.handleUnauthorized(),
    ...(options.telemetry === undefined ? {} : { telemetry: options.telemetry }),
  });

  return {
    auth,
    http,
    queryClient,
    async signInWithBearer(token, signal) {
      const verified = await verifyCredential(token, options, signal);
      if (!verified.ok) return verified;
      await auth.setToken({ token: verified.value });
      return ok(undefined);
    },
  };
}
