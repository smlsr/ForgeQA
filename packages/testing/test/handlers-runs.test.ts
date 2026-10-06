import { parse } from "@forge-qa/contracts/parse";
import { RunDetailSchema } from "@forge-qa/contracts/runs";
import { describe, expect, it } from "vitest";
import { setupMsw } from "../src/msw";
import { runPassRow } from "../src/fixtures/runs";
import { call, consoleClient, get, QA } from "./helpers";

const { state } = setupMsw();

describe("runs handlers", () => {
  it("AC-1 GET /v1/runs/run-1 with tok-t1-qa and p-hos returns the run-pass fixture and parses with RunDetailSchema", async () => {
    const client = consoleClient(QA.token, QA.project);
    const result = await client.get("/v1/runs/run-1", RunDetailSchema);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    const fixture = runPassRow(state.seed);
    expect(result.value).toMatchObject({
      id: fixture.id,
      projectId: "p-hos",
      ticketRef: "HOS-1",
      overall: "pass",
      cases: fixture.cases,
    });
    expect(result.value.stages).toHaveLength(13);
  });

  it("AC-1 the same read without the project header still works for a token with one project", async () => {
    const response = await get("/v1/runs/run-1", { token: QA.token });
    expect(response.status).toBe(200);
    expect(parse(RunDetailSchema, response.body).ok).toBe(true);
  });

  it("AC-1 lists the project's runs as contract Run rows with a cursor envelope", async () => {
    const response = await get("/v1/runs", QA);
    expect(response.status).toBe(200);
    const body = response.body as { items: { id: string; projectId: string }[]; nextCursor: string | null };
    expect(body.items.map((run) => run.id)).toEqual(
      expect.arrayContaining(["run-1", "run-fail-1", "run-risk-1", "run-running-1", "run-kicked-1"]),
    );
    expect(body.items.every((run) => run.projectId === "p-hos")).toBe(true);
    expect(body.nextCursor).toBeNull();
  });

  it("AC-1 filters runs by status", async () => {
    const response = await get("/v1/runs?status=fail", QA);
    expect((response.body as { items: { id: string }[] }).items.map((run) => run.id)).toEqual(["run-fail-1"]);
  });

  it("AC-4 a request without a Bearer token is 401 with the contract error body", async () => {
    const response = await get("/v1/runs/run-1");
    expect(response.status).toBe(401);
    expect(response.body).toEqual({ code: "unauthorized", message: "missing bearer token" });
  });

  it("AC-4 an unknown or expired token is 401 and never echoed back", async () => {
    for (const token of ["tok-nobody", "tok-expired"]) {
      const response = await get("/v1/runs/run-1", { token, project: "p-hos" });
      expect(response.status).toBe(401);
      expect(response.text).not.toContain(token);
    }
  });

  it("AC-2 tok-t1-loom reading a p-hos run gets 404 not_found in the IDOR shape, with or without a project header", async () => {
    const { request, expect: expected } = state.seed.idor;
    for (const project of [undefined, "p-hos", "p-loom"]) {
      const response = await get(request.path, { token: "tok-t1-loom", ...(project === undefined ? {} : { project }) });
      expect(response.status).toBe(expected.status);
      expect(response.body).toEqual(expected.body);
      for (const forbidden of expected.mustNotContain) expect(response.text).not.toContain(forbidden);
    }
  });

  it("AC-2 a token of another tenant also gets 404 for the p-hos run", async () => {
    const response = await get("/v1/runs/run-1", { token: "tok-t2-qa", project: "p-other" });
    expect(response.status).toBe(404);
    expect(response.body).toEqual({ code: "not_found", message: "run not found" });
  });

  it("AC-2 a list for a project the token does not reach is 404 project not found", async () => {
    const response = await get("/v1/runs", { token: "tok-t1-loom", project: "p-hos" });
    expect(response.status).toBe(404);
    expect(response.body).toEqual({ code: "not_found", message: "project not found" });
  });

  it("AC-4 a list without X-Forge-Project is 400 bad_request", async () => {
    const response = await get("/v1/runs", { token: QA.token });
    expect(response.status).toBe(400);
    expect(response.body).toMatchObject({ code: "bad_request" });
  });

  it("AC-4 a viewer can read but not change data", async () => {
    expect((await get("/v1/runs", { token: "tok-t1-viewer", project: "p-hos" })).status).toBe(200);
    const write = await call("POST", "/v1/runs/run-risk-1/cancel", { token: "tok-t1-viewer", project: "p-hos" });
    expect(write.status).toBe(403);
    expect(write.body).toMatchObject({ code: "forbidden" });
  });

  it("AC-4 a tenant admin without a header reads every project of its tenant", async () => {
    const response = await get("/v1/runs/run-loom-1", { token: "tok-t1-admin" });
    expect(response.status).toBe(200);
  });

  it("AC-4 starting a run needs a known ticket and returns the 202 Run, resumable by Idempotency-Key", async () => {
    const options = { ...QA, body: { ticketRef: "HOS-1" }, headers: { "Idempotency-Key": "k-1" } };
    const first = await call("POST", "/v1/runs", options);
    expect(first.status).toBe(202);
    expect(first.body).toMatchObject({ projectId: "p-hos", ticketRef: "HOS-1", status: "queued", pass: 3 });
    const again = await call("POST", "/v1/runs", options);
    expect(again.status).toBe(202);
    expect(again.body).toEqual(first.body);
    const conflict = await call("POST", "/v1/runs", { ...options, body: { ticketRef: "HOS-2" } });
    expect(conflict.status).toBe(409);
    expect(conflict.body).toMatchObject({ code: "idempotency_conflict" });
    const created = await get(`/v1/runs/${(first.body as { id: string }).id}`, QA);
    expect(created.status).toBe(200);
  });

  it("AC-4 starting a run for an unknown ticket is 404 and a bad body is 400 naming the path", async () => {
    expect((await call("POST", "/v1/runs", { ...QA, body: { ticketRef: "HOS-999" } })).status).toBe(404);
    const bad = await call("POST", "/v1/runs", { ...QA, body: { trigger: "manual" } });
    expect(bad.status).toBe(400);
    expect((bad.body as { message: string }).message).toContain("ticketRef");
    const notJson = await call("POST", "/v1/runs", { ...QA, headers: { "Content-Type": "text/plain" } });
    expect(notJson.status).toBe(400);
  });

  it("AC-4 stages, verdict, plan, resume and cancel answer for a run in scope", async () => {
    const stages = await get("/v1/runs/run-1/stages", QA);
    expect((stages.body as { items: unknown[] }).items).toHaveLength(13);
    expect(await get("/v1/runs/run-1/verdict", QA)).toMatchObject({ status: 200, body: { overall: "pass", runId: "run-1" } });
    expect((await get("/v1/runs/run-running-1/verdict", QA)).status).toBe(404);
    expect((await get("/v1/runs/run-1/plan", QA)).status).toBe(200);
    const plan = await call("POST", "/v1/runs/run-running-1/plan", { ...QA, body: { decision: "rework", reason: "narrow it" } });
    expect(plan.body).toMatchObject({ decision: "rework", state: "rework_requested" });
    const resumed = await call("POST", "/v1/runs/run-kicked-1/resume", { ...QA, body: { fromStage: "S02" } });
    expect(resumed).toMatchObject({ status: 202, body: { status: "running", fromStage: "S02" } });
    const cancelled = await call("POST", "/v1/runs/run-running-1/cancel", QA);
    expect(cancelled.body).toMatchObject({ status: "cancelled" });
  });
});
