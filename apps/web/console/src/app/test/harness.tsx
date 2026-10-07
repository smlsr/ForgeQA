import { webSessionAdapter, type SessionStorageAdapter } from "@forge-qa/platform/auth";
import { http, HttpResponse } from "msw";
import type { SetupServer } from "msw/node";
import { createMemoryHistory } from "@tanstack/react-router";
import { render, type RenderResult } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createApp } from "../app";
import type { ConsoleConfig } from "../../lib/config";
import { createConsoleSession, type ConsoleSession } from "../../lib/session";

export const API_BASE = "http://localhost:8787";

export interface SeenRequest {
  method: string;
  path: string;
  project: string | null;
  authorized: boolean;
}

export interface ConsoleHarness extends RenderResult {
  session: ConsoleSession;
  router: Awaited<ReturnType<typeof createApp>>["router"];
  storage: SessionStorageAdapter;
  requests: SeenRequest[];
  user: ReturnType<typeof userEvent.setup>;
}

export interface MountOptions {
  path?: string;
  /** Bearer token already stored in the session, as after an earlier sign-in. */
  token?: string;
  projectId?: string | null;
  fixtureTokens?: boolean;
  storage?: SessionStorageAdapter;
}

function seen(init: RequestInit | undefined, url: string): SeenRequest {
  const headers = new Headers(init?.headers);
  const parsed = new URL(url);
  return {
    method: init?.method ?? "GET",
    path: parsed.pathname,
    project: headers.get("X-Forge-Project"),
    authorized: headers.has("Authorization"),
  };
}

/** Mounts the whole console against the MSW handlers of `setupMsw()`, recording every request it sends. */
export async function mountConsole(options: MountOptions = {}): Promise<ConsoleHarness> {
  const requests: SeenRequest[] = [];
  const storage = options.storage ?? webSessionAdapter({ storage: window.sessionStorage });
  if (options.token !== undefined) {
    await storage.write({ token: options.token, projectId: options.projectId ?? null, expiresAt: null });
  }
  const session = createConsoleSession({
    baseUrl: API_BASE,
    storage,
    fetch: (input, init) => {
      requests.push(seen(init, String(input)));
      return globalThis.fetch(input, init);
    },
  });
  const config: ConsoleConfig = { apiBaseUrl: API_BASE, otlpUrl: undefined, fixtureTokens: options.fixtureTokens ?? false };
  const history = createMemoryHistory({ initialEntries: [options.path ?? "/qa"] });
  const { router, element } = await createApp({ session, config, history });
  const rendered = render(element);
  return { ...rendered, session, router, storage, requests, user: userEvent.setup() };
}

/** mock-api has no GET /v1/dashboard until the dashboard ticket defines it, so shell tests answer it themselves. */
export function stubDashboard(server: SetupServer, body: Record<string, unknown> = { approvalsPending: 3, manualPending: 2 }): void {
  server.use(http.get("*/v1/dashboard", () => HttpResponse.json(body)));
}

export function failWith(server: SetupServer, path: string, status: number, code: string, message: string): void {
  server.use(http.get(`*${path}`, () => HttpResponse.json({ code, message }, { status })));
}
