// @vitest-environment jsdom
import { error as reportError } from "@forge-qa/platform/telemetry";
import { setupMsw } from "@forge-qa/testing/msw";
import { renderHook } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import {
  NO_PROJECT,
  dashboardKeys,
  decode,
  fetchContract,
  invalidateAll,
  isContractFailure,
  seg,
  shouldRetry,
  useDashboard,
  useScope,
  withCursor,
} from "./dashboard";
import { OTHER_PROJECT, PROJECT, createQueryClient, expectProjectScoped, queryData, queryFailure, renderApi } from "./test/harness";

vi.mock("@forge-qa/platform/telemetry", async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  error: vi.fn(),
}));

const msw = setupMsw();

beforeEach(() => {
  vi.mocked(reportError).mockClear();
});

const Counters = z.object({ inFlight: z.number(), pending: z.number() });

/** A body that satisfies GET /v1/dashboard in api/openapi/forge-qa-console.yaml. */
const dashboardBody = (overrides: Record<string, unknown> = {}) => ({
  inFlight: 0,
  workQueue: { byState: { queued: 0, running: 0 } },
  manualQueue: { pending: 0, inReview: 0, slaAtRisk: 0 },
  lastVerdicts: [],
  costTodayUsdMicros: 0,
  costMonthUsdMicros: 0,
  budgetMonthUsdMicros: 0,
  integrityFailures7d: 0,
  openClarifications: 0,
  openApprovals: 0,
  kickedBack7d: 0,
  passRate30d: null,
  ...overrides,
});

describe("dashboard api and the shared plumbing", () => {
  it("AC-4 every dashboard key starts with the project id and the resource name", () => {
    expectProjectScoped(dashboardKeys, "dashboard");
  });

  it("AC-4 two projects never share a cache entry", async () => {
    msw.server.use(
      http.get("*/v1/dashboard", ({ request }) =>
        HttpResponse.json(dashboardBody({ inFlight: request.headers.get("X-Forge-Project") === PROJECT ? 1 : 2 })),
      ),
    );
    const client = createQueryClient();
    const hos = await queryData(() => useDashboard(), { client });
    const loom = await queryData(() => useDashboard(), { client, project: OTHER_PROJECT });
    expect(hos.inFlight).toBe(1);
    expect(loom.inFlight).toBe(2);
    expect(client.getQueryData(dashboardKeys.summary(PROJECT))).toMatchObject({ inFlight: 1 });
    expect(client.getQueryData(dashboardKeys.summary(OTHER_PROJECT))).toMatchObject({ inFlight: 2 });
  });

  it("AC-5 useDashboard reads /v1/dashboard", async () => {
    const body = dashboardBody({ inFlight: 2, openApprovals: 5 });
    msw.server.use(http.get("*/v1/dashboard", () => HttpResponse.json(body)));
    expect(await queryData(() => useDashboard())).toEqual(body);
  });

  it("AC-3 a response that breaks its schema ends in a ContractError and reports telemetry once", async () => {
    msw.server.use(http.get("*/v1/dashboard", () => HttpResponse.json({ inFlight: "many" })));
    const view = await renderApi(() => {
      const scope = useScope();
      return { scope, ready: scope.ready };
    });
    let failure: unknown;
    try {
      await fetchContract(view.result.current.scope, { path: "/v1/dashboard", schema: Counters });
    } catch (thrown) {
      failure = thrown;
    }
    expect(isContractFailure(failure)).toBe(true);
    expect(failure).toMatchObject({ kind: "Contract", method: "GET", path: "/v1/dashboard" });
    expect((failure as { issues: { path: string }[] }).issues.map((issue) => issue.path).sort()).toEqual(["inFlight", "pending"]);
    expect((failure as { message: string }).message).toContain("inFlight");
    expect(reportError).toHaveBeenCalledTimes(1);
    const reported = vi.mocked(reportError).mock.calls[0];
    expect(reported?.[0]).toBeInstanceOf(Error);
    expect((reported?.[0] as Error).message).toContain("GET /v1/dashboard");
  });

  it("AC-3 a contract failure is final: the query is not retried", () => {
    const contract = { kind: "Contract" as const, message: "x", issues: [], method: "GET", path: "/v1/x" };
    expect(shouldRetry(0, contract)).toBe(false);
    expect(shouldRetry(0, { kind: "NotFound", message: "x", method: "GET", path: "/v1/x" })).toBe(false);
    expect(shouldRetry(0, { kind: "Server", message: "x", method: "GET", path: "/v1/x" })).toBe(true);
    expect(shouldRetry(1, { kind: "Server", message: "x", method: "GET", path: "/v1/x" })).toBe(false);
  });

  it("AC-3 decode returns parsed data and strips what the contract does not name", () => {
    expect(decode(Counters, { inFlight: 1, pending: 2, extra: true }, { method: "GET", path: "/v1/dashboard" })).toEqual({
      inFlight: 1,
      pending: 2,
    });
    expect(reportError).not.toHaveBeenCalled();
  });

  it("AC-3 a transport failure surfaces as the ApiError and is not reported as a contract error", async () => {
    msw.server.use(http.get("*/v1/dashboard", () => HttpResponse.json({ code: "forbidden", message: "no" }, { status: 403 })));
    expect(await queryFailure(() => useDashboard())).toMatchObject({ kind: "Forbidden", status: 403, code: "forbidden" });
    expect(reportError).not.toHaveBeenCalled();
  });

  it("AC-5 a query stays disabled and sends nothing while no project is selected", async () => {
    let requests = 0;
    msw.server.use(
      http.get("*/v1/dashboard", () => {
        requests += 1;
        return HttpResponse.json({});
      }),
    );
    const view = await renderApi(() => ({ scope: useScope(), dashboard: useDashboard() }), { project: null });
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(view.result.current.scope).toMatchObject({ project: NO_PROJECT, ready: false });
    expect(view.result.current.dashboard.fetchStatus).toBe("idle");
    expect(requests).toBe(0);
  });

  it("AC-5 the HTTP client carries the selected project in X-Forge-Project", async () => {
    let header: string | null = null;
    msw.server.use(
      http.get("*/v1/dashboard", ({ request }) => {
        header = request.headers.get("X-Forge-Project");
        return HttpResponse.json(dashboardBody());
      }),
    );
    await queryData(() => useDashboard(), { project: OTHER_PROJECT });
    expect(header).toBe(OTHER_PROJECT);
  });

  it("AC-5 withCursor keeps nextCursor, which the generated list schemas drop", () => {
    const page = withCursor(z.object({ items: z.array(z.string()) }));
    expect(page.parse({ items: ["a"], nextCursor: "c2", extra: 1 })).toEqual({ items: ["a"], nextCursor: "c2" });
    expect(page.safeParse({ items: [], nextCursor: "not a cursor!" }).success).toBe(false);
  });

  it("AC-5 invalidateAll invalidates every key and waits for all of them", async () => {
    const client = createQueryClient();
    let finished = 0;
    const spy = vi.spyOn(client, "invalidateQueries").mockImplementation(async () => {
      await new Promise((resolve) => setTimeout(resolve, 10));
      finished += 1;
    });
    await invalidateAll(client, [["a"], ["b"]]);
    expect(spy.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([["a"], ["b"]]);
    expect(finished).toBe(2);
  });

  it("AC-5 seg encodes a path segment", () => {
    expect(seg("a/b?c")).toBe("a%2Fb%3Fc");
  });

  it("AC-5 hooks outside the providers fail with a clear message", () => {
    expect(() => renderHook(() => useDashboard())).toThrow("useHttp must be used inside HttpClientProvider");
  });
});
