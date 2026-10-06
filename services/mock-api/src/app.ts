import { createHandlers } from "@forge-qa/testing/handlers/all";
import { createState, type MockState } from "@forge-qa/testing/state";
import { getResponse } from "msw";
import { Hono } from "hono";
import { cors } from "hono/cors";

/** The console dev server and Playwright run on :3100. */
export const DEFAULT_CORS_ORIGINS = ["http://localhost:3100", "http://127.0.0.1:3100"];

export interface AppOptions {
  state?: MockState;
  corsOrigins?: string[];
}

export interface MockApp {
  app: Hono;
  state: MockState;
}

/**
 * The `@forge-qa/testing` MSW handlers behind Hono. `POST /__reset` restores the seeded state; a
 * request no handler mirrors is 501 so a page ticket sees the gap instead of an empty 404.
 */
export function createApp(options: AppOptions = {}): MockApp {
  const state = options.state ?? createState();
  const handlers = createHandlers(state);
  const app = new Hono();

  app.use(
    "*",
    cors({
      origin: options.corsOrigins ?? DEFAULT_CORS_ORIGINS,
      allowMethods: ["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"],
      allowHeaders: ["Authorization", "Content-Type", "X-Forge-Project", "Idempotency-Key", "Last-Event-ID", "traceparent"],
      exposeHeaders: ["Retry-After"],
      maxAge: 600,
    }),
  );

  app.post("/__reset", (c) => {
    state.reset();
    return c.body(null, 204);
  });

  app.all("*", async (c) => {
    const response = await getResponse(handlers, c.req.raw);
    if (response !== undefined) return response;
    const { pathname } = new URL(c.req.url);
    return c.json({ code: "not_implemented", message: `mock-api has no handler for ${c.req.method} ${pathname}` }, 501);
  });

  return { app, state };
}
