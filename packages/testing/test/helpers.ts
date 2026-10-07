import { createHttpClient } from "@forge-qa/platform/http";

export const BASE = "http://mock.test";

export interface CallOptions {
  token?: string;
  project?: string;
  body?: unknown;
  headers?: Record<string, string>;
}

export interface Called {
  status: number;
  body: unknown;
  headers: Headers;
  text: string;
}

/** A raw request through whichever fetch is active (MSW in Vitest), returning status, JSON body and headers. */
export async function call(method: string, path: string, options: CallOptions = {}): Promise<Called> {
  const headers: Record<string, string> = { ...options.headers };
  if (options.token !== undefined) headers.Authorization = `Bearer ${options.token}`;
  if (options.project !== undefined) headers["X-Forge-Project"] = options.project;
  const init: RequestInit = { method, headers };
  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json";
    init.body = JSON.stringify(options.body);
  }
  const response = await fetch(`${BASE}${path}`, init);
  const text = await response.text();
  let body: unknown;
  try {
    body = text.length > 0 ? (JSON.parse(text) as unknown) : undefined;
  } catch {
    body = undefined;
  }
  return { status: response.status, body, headers: response.headers, text };
}

export const get = (path: string, options?: CallOptions) => call("GET", path, options);

/** The console's HTTP client from `@forge-qa/platform/http`, pointed at the mock origin. */
export function consoleClient(token: string, project?: string) {
  return createHttpClient({
    fetch: (input, init) => fetch(input, init),
    baseUrl: BASE,
    getToken: () => token,
    ...(project === undefined ? {} : { getProject: () => project }),
    retry: { retries: 0 },
  });
}

export const QA = { token: "tok-t1-qa", project: "p-hos" } as const;
