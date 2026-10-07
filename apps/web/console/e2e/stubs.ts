import type { BrowserContext } from "@playwright/test";

export interface ShellCounts {
  approvalsPending?: number;
  manualPending?: number;
}

const CORS_HEADERS = {
  "access-control-allow-headers": "Authorization, Content-Type, X-Forge-Project, Idempotency-Key, traceparent",
  "access-control-allow-methods": "GET, OPTIONS",
  vary: "Origin",
};

/**
 * mock-api has no GET /v1/dashboard until the dashboard ticket defines it, and an unanswered request would
 * be a console error. The shell counters are answered here, with the CORS answers a browser expects.
 */
export async function stubDashboard(context: BrowserContext, counts: ShellCounts = { approvalsPending: 3, manualPending: 2 }): Promise<void> {
  await context.route("**/v1/dashboard", async (route) => {
    const origin = (await route.request().headerValue("origin")) ?? "*";
    const headers = { ...CORS_HEADERS, "access-control-allow-origin": origin };
    if (route.request().method() === "OPTIONS") {
      await route.fulfill({ status: 204, headers });
      return;
    }
    await route.fulfill({ status: 200, headers, contentType: "application/json", body: JSON.stringify(counts) });
  });
}

export const SESSION_KEY = "forge-qa.session";

/** Stores a session the way the web adapter does, so the page starts signed in. */
export async function seedSession(context: BrowserContext, token: string, projectId: string | null = null): Promise<void> {
  await context.addInitScript(
    ([key, value]) => {
      if (window.sessionStorage.getItem(key) === null) window.sessionStorage.setItem(key, value);
    },
    [SESSION_KEY, JSON.stringify({ token, projectId, expiresAt: null })] as const,
  );
}
