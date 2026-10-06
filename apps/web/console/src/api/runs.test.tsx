// @vitest-environment jsdom
import { sseResponse } from "@forge-qa/testing/sse";
import { setupMsw } from "@forge-qa/testing/msw";
import { error as reportError } from "@forge-qa/platform/telemetry";
import { waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useInfiniteQuery } from "@tanstack/react-query";
import { dashboardKeys, useScope } from "./dashboard";
import {
  applyRunEvent,
  applyStageCompleted,
  runBundleFilePath,
  runExportPath,
  runsKeys,
  useCancelRun,
  useDecideRunPlan,
  useResumeRun,
  useRun,
  useRunEvents,
  useRunPlan,
  useRunSelections,
  useRunStages,
  useRunVerdict,
  useRuns,
  useStartRun,
  runsQueries,
} from "./runs";
import {
  OTHER_PROJECT,
  PROJECT,
  createQueryClient,
  expectProjectScoped,
  queryData,
  queryFailure,
  renderApi,
  runMutation,
} from "./test/harness";

vi.mock("@forge-qa/platform/telemetry", async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  error: vi.fn(),
}));

const msw = setupMsw();

beforeEach(() => {
  vi.mocked(reportError).mockClear();
});

interface Page {
  items: { id: string; ticketRef: string }[];
  nextCursor: string | null;
}

describe("runs api", () => {
  it("AC-1 stage.completed S04 updates runsKeys.stages in place without a refetch", async () => {
    let stageFetches = 0;
    msw.server.use(
      http.get("*/v1/runs/run-1/stages", () => {
        stageFetches += 1;
        return HttpResponse.json({
          items: [
            { id: "run-1-S03", runId: "run-1", stage: "S03", status: "ok", output: null, costUsdMicros: 0 },
            { id: "run-1-S04", runId: "run-1", stage: "S04", status: "awaiting", output: null, costUsdMicros: 0 },
          ],
          nextCursor: null,
        });
      }),
      http.get("*/v1/runs/run-1/events", ({ request }) =>
        sseResponse(
          [
            {
              id: 1,
              event: "com.forgeqa.stage.completed",
              data: { runId: "run-1", stage: "S04", status: "ok", costUsdMicros: 1200 },
            },
          ],
          { keepOpen: true, heartbeatMs: 60_000, signal: request.signal },
        ),
      ),
    );
    const loaded = await renderApi(() => useRunStages("run-1"));
    await waitFor(() => {
      expect(loaded.result.current.isSuccess).toBe(true);
    });
    const view = await renderApi(() => useRunEvents("run-1"), { client: loaded.client });
    await waitFor(() => {
      const items = (view.client.getQueryData(runsKeys.stages(PROJECT, "run-1")) as { items: { stage: string; status: string }[] }).items;
      expect(items.find((row) => row.stage === "S04")?.status).toBe("ok");
    });
    const cached = view.client.getQueryData(runsKeys.stages(PROJECT, "run-1")) as { items: Record<string, unknown>[] };
    expect(cached.items).toHaveLength(2);
    expect(cached.items[1]).toMatchObject({ stage: "S04", status: "ok", costUsdMicros: 1200 });
    expect(cached.items[0]).toMatchObject({ stage: "S03", status: "ok" });
    expect(stageFetches).toBe(1);
    view.unmount();
    loaded.unmount();
  });

  it("AC-1 a stage with no row yet is appended and a cache that was never loaded stays empty", async () => {
    const appended = applyStageCompleted(
      { items: [], nextCursor: null },
      { runId: "run-1", stage: "S05", status: "fail" },
    ) as { items: Record<string, unknown>[] };
    expect(appended.items).toEqual([expect.objectContaining({ id: "run-1-S05", stage: "S05", status: "fail" })]);
    expect(applyStageCompleted(undefined, { runId: "run-1", stage: "S05", status: "ok" })).toBeUndefined();
  });

  it("AC-1 an event for a stage list that is still loading, or was never loaded, refetches it once", () => {
    const client = createQueryClient();
    const spy = vi.spyOn(client, "invalidateQueries");
    applyRunEvent(client, PROJECT, "run-1", "com.forgeqa.stage.completed", { runId: "run-1", stage: "S04", status: "ok" });
    expect(spy).toHaveBeenCalledWith({ queryKey: runsKeys.stages(PROJECT, "run-1") });
    expect(client.getQueryData(runsKeys.stages(PROJECT, "run-1"))).toBeUndefined();
  });

  it("AC-1 an event that breaks its contract is reported once and changes nothing", () => {
    const client = createQueryClient();
    client.setQueryData(runsKeys.stages(PROJECT, "run-1"), { items: [], nextCursor: null });
    applyRunEvent(client, PROJECT, "run-1", "com.forgeqa.stage.completed", { runId: "run-1", stage: 4 });
    expect(client.getQueryData(runsKeys.stages(PROJECT, "run-1"))).toEqual({ items: [], nextCursor: null });
    expect(reportError).toHaveBeenCalledTimes(1);
  });

  it("AC-3 a response that breaks its contract ends in a ContractError and reports telemetry once", async () => {
    msw.server.use(http.get("*/v1/runs/run-1", () => HttpResponse.json({ id: 7, status: "running" })));
    const view = await renderApi(() => useRun("run-1"));
    await waitFor(() => {
      expect(view.result.current.isError).toBe(true);
    });
    const failure = view.result.current.error;
    expect(failure).toMatchObject({ kind: "Contract", method: "GET", path: "/v1/runs/run-1" });
    expect(failure?.message).toContain("id: ");
    expect(failure && "issues" in failure && failure.issues.map((issue) => issue.path)).toContain("projectId");
    expect(view.result.current.data).toBeUndefined();
    expect(reportError).toHaveBeenCalledTimes(1);
    expect(vi.mocked(reportError).mock.calls[0]?.[1]).toMatchObject({ "http.route": "/v1/runs/:id" });
  });

  it("AC-3 a transport failure is an ApiError and is not reported as a contract error", async () => {
    const failure = await queryFailure(() => useRun("run-missing"));
    expect(failure).toMatchObject({ kind: "NotFound", status: 404 });
    expect(reportError).not.toHaveBeenCalled();
  });

  it("AC-4 every runs key starts with the project id and the resource name", async () => {
    expectProjectScoped(runsKeys, "runs");
    const client = createQueryClient();
    await queryData(() => useRuns(), { client });
    await queryData(() => useRuns(), { client, project: OTHER_PROJECT });
    expect(client.getQueryCache().findAll({ queryKey: [PROJECT, "runs"] })).toHaveLength(1);
    expect(client.getQueryCache().findAll({ queryKey: [OTHER_PROJECT, "runs"] })).toHaveLength(1);
  });

  it("AC-5 queries: list, detail, stages, verdict, plan and selections parse against the contracts", async () => {
    const list = (await queryData(() => useRuns())) as Page;
    expect(list.items.length).toBeGreaterThan(0);
    const filtered = (await queryData(() => useRuns({ status: "running" }))) as Page;
    expect(filtered.items.length).toBeLessThan(list.items.length);
    const first = list.items[0];
    if (first === undefined) throw new Error("seed has no runs");
    const detail = await queryData(() => useRun(first.id));
    expect(detail.id).toBe(first.id);
    expect(await queryData(() => useRunStages(first.id))).toHaveProperty("items");
    expect(await queryData(() => useRunPlan(first.id))).toBeTruthy();
    expect(await queryData(() => useRunSelections(first.id))).toHaveProperty("items");
    const failed = await queryFailure(() => useRunVerdict("run-running-1"));
    expect(failed.kind).toBe("NotFound");
  });

  it("AC-5 the infinite list asks for the next page with the server cursor", async () => {
    const cursors: (string | null)[] = [];
    msw.server.use(
      http.get("*/v1/runs", ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        cursors.push(cursor);
        return HttpResponse.json(
          cursor === null
            ? { items: [{ id: "r1", projectId: PROJECT, ticketRef: "T-1", pass: 1, status: "done" }], nextCursor: "c2" }
            : { items: [{ id: "r2", projectId: PROJECT, ticketRef: "T-2", pass: 1, status: "done" }], nextCursor: null },
        );
      }),
    );
    const paged = await renderApi(() => useInfiniteQuery(runsQueries.infinite(useScope())));
    await waitFor(() => {
      expect(paged.result.current.isSuccess).toBe(true);
    });
    expect(paged.result.current.hasNextPage).toBe(true);
    await paged.result.current.fetchNextPage();
    await waitFor(() => {
      expect(paged.result.current.data?.pages).toHaveLength(2);
    });
    expect(paged.result.current.hasNextPage).toBe(false);
    expect(cursors).toEqual([null, "c2"]);
  });

  it("AC-5 start run sends an Idempotency-Key and invalidates runs, dashboard and the work queue", async () => {
    const list = (await queryData(() => useRuns())) as Page;
    const ticketRef = list.items[0]?.ticketRef ?? "";
    let key: string | null = null;
    msw.server.use(
      http.post("*/v1/runs", ({ request }) => {
        key = request.headers.get("Idempotency-Key");
        return HttpResponse.json(
          { id: "run-new", projectId: PROJECT, ticketRef, pass: 2, status: "queued" },
          { status: 202 },
        );
      }),
    );
    const done = await runMutation(() => useStartRun(), { ticketRef });
    expect(done.result).toMatchObject({ id: "run-new", status: "queued" });
    expect(key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      runsKeys.all(PROJECT),
      dashboardKeys.all(PROJECT),
      [PROJECT, "queue"],
    ]);
  });

  it("AC-5 a body that breaks its contract is never sent", async () => {
    const posts: string[] = [];
    msw.server.use(
      http.post("*/v1/runs", () => {
        posts.push("sent");
        return HttpResponse.json({}, { status: 202 });
      }),
    );
    await expect(runMutation(() => useStartRun(), {} as never)).rejects.toMatchObject({ kind: "Contract" });
    expect(posts).toHaveLength(0);
    expect(reportError).toHaveBeenCalledTimes(1);
  });

  it("AC-5 cancel, resume and plan decisions invalidate the run they touch", async () => {
    const cancelled = await runMutation(() => useCancelRun(), { id: "run-running-1" });
    expect(cancelled.result).toMatchObject({ id: "run-running-1", status: "cancelled" });
    expect(cancelled.invalidated).toContainEqual(runsKeys.detail(PROJECT, "run-running-1"));
    expect(cancelled.invalidated).toContainEqual(dashboardKeys.summary(PROJECT));

    const resumed = await runMutation(() => useResumeRun(), { id: "run-running-1", body: { fromStage: "S04" } });
    expect(resumed.result).toMatchObject({ fromStage: "S04" });
    expect(resumed.invalidated).toContainEqual(runsKeys.detail(PROJECT, "run-running-1"));

    const decided = await runMutation(() => useDecideRunPlan(), {
      id: "run-running-1",
      body: { decision: "rework", reason: "missing AC-3" },
    });
    expect(decided.result).toMatchObject({ decision: "rework" });
    expect(decided.invalidated).toContainEqual(runsKeys.plan(PROJECT, "run-running-1"));
  });

  it("AC-5 run.finished updates the cached detail in place and refreshes the verdict", async () => {
    const client = createQueryClient();
    const spy = vi.spyOn(client, "invalidateQueries");
    client.setQueryData(runsKeys.detail(PROJECT, "run-1"), { id: "run-1", overall: "running" });
    applyRunEvent(client, PROJECT, "run-1", "com.forgeqa.run.finished", { runId: "run-1", overall: "pass" });
    expect(client.getQueryData(runsKeys.detail(PROJECT, "run-1"))).toEqual({ id: "run-1", overall: "pass" });
    const keys = spy.mock.calls.map(([filters]) => filters?.queryKey);
    expect(keys).toContainEqual(runsKeys.verdict(PROJECT, "run-1"));
    expect(keys).toContainEqual(dashboardKeys.summary(PROJECT));
  });

  it("AC-5 path helpers encode the id and the file", () => {
    expect(runBundleFilePath("run 1", "a/b.json")).toBe("/v1/runs/run%201/bundle/a%2Fb.json");
    expect(runExportPath("run-1")).toBe("/v1/runs/run-1/export");
  });
});
