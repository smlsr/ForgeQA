import { getResponse } from "msw";
import { describe, expect, it } from "vitest";
import { z } from "zod";
import { defineRoute } from "../src/kit";
import { createState } from "../src/state";

const request = (path: string) =>
  new Request(`http://mock.test${path}`, { headers: { Authorization: "Bearer tok-t1-qa", "X-Forge-Project": "p-hos" } });

describe("contract validation of mock responses", () => {
  it("AC-4 a body that breaks its schema is 500 mock_contract_violation naming the operation and the path", async () => {
    const state = createState();
    const handler = defineRoute(state, {
      method: "get",
      path: "/v1/broken",
      op: "getBroken",
      access: "project",
      schema: z.object({ overall: z.enum(["pass", "fail"]) }),
      handle: () => ({ body: { overall: "maybe" } }),
    });
    const response = await getResponse([handler], request("/v1/broken"));
    expect(response?.status).toBe(500);
    const body = (await response?.json()) as { code: string; message: string };
    expect(body.code).toBe("mock_contract_violation");
    expect(body.message).toContain("getBroken");
    expect(body.message).toContain("overall");
    expect(state.violations).toHaveLength(1);
  });

  it("AC-4 a body that satisfies its schema is returned unchanged and records nothing", async () => {
    const state = createState();
    const handler = defineRoute(state, {
      method: "get",
      path: "/v1/fine",
      access: "project",
      schema: z.object({ overall: z.enum(["pass", "fail"]) }),
      handle: () => ({ body: { overall: "pass", extra: 1 } }),
    });
    const response = await getResponse([handler], request("/v1/fine"));
    expect(await response?.json()).toEqual({ overall: "pass", extra: 1 });
    expect(state.violations).toEqual([]);
  });

  it("AC-4 reset clears violations, ids and idempotency memory", () => {
    const state = createState();
    state.violations.push("x");
    state.idempotency.set("k", { fingerprint: "f", status: 200, body: {} });
    expect(state.nextId("run")).toBe("run-new-1");
    state.store.runs.length = 0;
    state.reset();
    expect(state.violations).toEqual([]);
    expect(state.idempotency.size).toBe(0);
    expect(state.nextId("run")).toBe("run-new-1");
    expect(state.store.runs.length).toBeGreaterThan(0);
  });
});
