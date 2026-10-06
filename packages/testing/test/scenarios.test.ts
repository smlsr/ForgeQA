import { describe, expect, it } from "vitest";
import { setupMsw } from "../src/msw";
import { call, get, QA } from "./helpers";

setupMsw({ slowMs: 120 });

describe("scenario switches", () => {
  it("AC-4 ?scenario=403 answers 403 forbidden on any route", async () => {
    for (const path of ["/v1/runs", "/v1/runs/run-1", "/v1/skills"]) {
      const response = await get(`${path}${path.includes("?") ? "&" : "?"}scenario=403`, QA);
      expect(response.status).toBe(403);
      expect(response.body).toMatchObject({ code: "forbidden" });
    }
  });

  it("AC-4 ?scenario=500 answers 500 internal with the contract error body", async () => {
    const response = await get("/v1/runs?scenario=500", QA);
    expect(response.status).toBe(500);
    expect(response.body).toEqual({ code: "internal", message: "scenario: internal error" });
  });

  it("AC-4 ?scenario=empty returns an empty page on list routes and is ignored on single reads", async () => {
    const list = await get("/v1/runs?scenario=empty", QA);
    expect(list).toMatchObject({ status: 200, body: { items: [], nextCursor: null } });
    const single = await get("/v1/runs/run-1?scenario=empty", QA);
    expect(single).toMatchObject({ status: 200, body: { id: "run-1" } });
  });

  it("AC-4 ?scenario=slow waits slowMs and then answers normally", async () => {
    const started = performance.now();
    const response = await get("/v1/runs/run-1?scenario=slow", QA);
    expect(performance.now() - started).toBeGreaterThanOrEqual(100);
    expect(response.status).toBe(200);
  });

  it("AC-4 an unknown scenario is 400 and auth is checked before any scenario", async () => {
    expect((await get("/v1/runs?scenario=weird", QA)).status).toBe(400);
    expect((await get("/v1/runs?scenario=500")).status).toBe(401);
    expect((await get("/v1/runs?scenario=403", { token: "tok-t1-loom", project: "p-hos" })).status).toBe(404);
  });

  it("AC-4 a write is refused by scenario 403 before it changes anything", async () => {
    const response = await call("POST", "/v1/runs/run-running-1/cancel?scenario=403", QA);
    expect(response.status).toBe(403);
    expect((await get("/v1/runs/run-running-1", QA)).body).toMatchObject({ status: "running" });
  });
});
