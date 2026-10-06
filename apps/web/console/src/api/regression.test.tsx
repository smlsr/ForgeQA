// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import { runsKeys } from "./runs";
import {
  regressionKeys,
  useCreateRegressionPlan,
  useDeleteRegressionPlan,
  useRegressionPlan,
  useRegressionPlans,
  useRunRegressionPlan,
  useUpdateRegressionPlan,
} from "./regression";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("regression api", () => {
  it("AC-4 every regression key starts with the project id and the resource name", () => {
    expectProjectScoped(regressionKeys, "regression");
  });

  it("AC-5 useRegressionPlans parses /v1/regression/plans and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/regression/plans", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useRegressionPlans({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/regression/plans");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useRegressionPlan parses /v1/regression/plans/rp-1", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/regression/plans/rp-1", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"id": "rp-1"});
      }),
    );
    const data = await queryData(() => useRegressionPlan("rp-1"));
    expect(data).toMatchObject({"id": "rp-1"});
    expect(seen?.pathname).toBe("/v1/regression/plans/rp-1");
  });

  it("AC-5 useCreateRegressionPlan calls POST /v1/regression/plans with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/regression/plans", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "rp-2"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateRegressionPlan(), {"name": "Nightly"});
    expect(done.result).toEqual({"id": "rp-2"});
    expect(seen?.body).toEqual({"name": "Nightly"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      regressionKeys.plans(PROJECT),
    ]);
  });

  it("AC-5 useUpdateRegressionPlan calls PUT /v1/regression/plans/rp-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/regression/plans/rp-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "rp-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateRegressionPlan(), { id: "rp-1", body: {"name": "Nightly full"} });
    expect(done.result).toEqual({"id": "rp-1"});
    expect(seen?.body).toEqual({"name": "Nightly full"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      regressionKeys.plan(PROJECT, "rp-1"),
      regressionKeys.plans(PROJECT),
    ]);
  });

  it("AC-5 useDeleteRegressionPlan calls DELETE /v1/regression/plans/rp-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/regression/plans/rp-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteRegressionPlan(), { id: "rp-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      regressionKeys.plans(PROJECT),
      regressionKeys.plan(PROJECT, "rp-1"),
    ]);
  });

  it("AC-5 useRunRegressionPlan calls POST /v1/regression/plans/rp-1/run with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/regression/plans/rp-1/run", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "run-new"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useRunRegressionPlan(), { id: "rp-1" });
    expect(done.result).toEqual({"id": "run-new"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      regressionKeys.plan(PROJECT, "rp-1"),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

});
