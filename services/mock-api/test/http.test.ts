import { RunDetailSchema } from "@forge-qa/contracts/runs";
import { parse } from "@forge-qa/contracts/parse";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { startServer, type Listening } from "../src/listen";
import { headers } from "./helpers";

let listening: Listening;
let base: string;

beforeAll(async () => {
  listening = await startServer({ port: 0, slowMs: 50 });
  base = `http://127.0.0.1:${listening.port}`;
});

afterAll(async () => {
  await listening.close();
});

describe("mock-api over HTTP", () => {
  it("AC-4 serves the handlers on a real socket", async () => {
    const response = await fetch(`${base}/v1/runs/run-1`, { headers: headers("tok-t1-qa", "p-hos") });
    expect(response.status).toBe(200);
    expect(parse(RunDetailSchema, await response.json()).ok).toBe(true);
  });

  it("AC-2 answers the IDOR read over HTTP with 404 and the contract error body", async () => {
    const response = await fetch(`${base}/v1/runs/run-1`, { headers: headers("tok-t1-loom") });
    expect(response.status).toBe(404);
    expect(await response.json()).toEqual({ code: "not_found", message: "run not found" });
  });

  it("AC-4 allows the console origin :3100 in the CORS preflight and refuses others", async () => {
    const preflight = (origin: string) =>
      fetch(`${base}/v1/runs`, {
        method: "OPTIONS",
        headers: {
          Origin: origin,
          "Access-Control-Request-Method": "GET",
          "Access-Control-Request-Headers": "authorization,x-forge-project",
        },
      });
    const allowed = await preflight("http://localhost:3100");
    expect(allowed.status).toBe(204);
    expect(allowed.headers.get("Access-Control-Allow-Origin")).toBe("http://localhost:3100");
    expect(allowed.headers.get("Access-Control-Allow-Headers")?.toLowerCase()).toContain("x-forge-project");
    const refused = await preflight("http://evil.example");
    expect(refused.headers.get("Access-Control-Allow-Origin")).toBeNull();
  });

  it("AC-4 adds the CORS origin header to a real response", async () => {
    const response = await fetch(`${base}/v1/runs`, { headers: { ...headers("tok-t1-qa", "p-hos"), Origin: "http://localhost:3100" } });
    expect(response.headers.get("Access-Control-Allow-Origin")).toBe("http://localhost:3100");
  });

  it("AC-4 streams run events as text/event-stream", async () => {
    const response = await fetch(`${base}/v1/runs/run-1/events`, { headers: headers("tok-t1-qa", "p-hos") });
    expect(response.headers.get("Content-Type")).toContain("text/event-stream");
    const text = await response.text();
    expect(text).toContain("event: com.forgeqa.run.started");
    expect(text).toContain("event: com.forgeqa.run.finished");
  });

  it("AC-4 applies ?scenario=slow with the configured delay", async () => {
    const started = performance.now();
    const response = await fetch(`${base}/v1/runs?scenario=slow`, { headers: headers("tok-t1-qa", "p-hos") });
    expect(response.status).toBe(200);
    expect(performance.now() - started).toBeGreaterThanOrEqual(40);
  });

  it("AC-4 answers 501 not_implemented for an endpoint no handler mirrors", async () => {
    const response = await fetch(`${base}/v1/scout/s-1`, { headers: headers("tok-t1-qa", "p-hos") });
    expect(response.status).toBe(501);
    expect(await response.json()).toEqual({ code: "not_implemented", message: "mock-api has no handler for GET /v1/scout/s-1" });
  });

  it("AC-4 resets over HTTP", async () => {
    await fetch(`${base}/v1/runs/run-running-1/cancel`, { method: "POST", headers: headers("tok-t1-qa", "p-hos") });
    expect((await fetch(`${base}/__reset`, { method: "POST" })).status).toBe(204);
    const run = (await (await fetch(`${base}/v1/runs/run-running-1`, { headers: headers("tok-t1-qa", "p-hos") })).json()) as { status: string };
    expect(run.status).toBe("running");
  });
});
