import { parse } from "@forge-qa/contracts/parse";
import { ErrorBodySchema } from "@forge-qa/contracts/errors";
import { RunDetailSchema } from "@forge-qa/contracts/runs";
import { describe, expect, it } from "vitest";
import { headers, newApp, seed } from "./helpers";

describe("cross-project reads", () => {
  it("AC-2 tok-t1-loom reading the p-hos run is 404 with the IDOR body from idor-run.json", async () => {
    const { request, expect: expected } = seed.idor;
    const { app } = newApp();
    const response = await app.request(request.path, { method: request.method, headers: { Authorization: request.authorization } });
    const text = await response.text();
    expect(response.status).toBe(expected.status);
    expect(JSON.parse(text)).toEqual(expected.body);
    expect(parse(ErrorBodySchema, JSON.parse(text)).ok).toBe(true);
    for (const forbidden of expected.mustNotContain) expect(text).not.toContain(forbidden);
  });

  it("AC-2 the answer is the same whichever project header tok-t1-loom sends", async () => {
    const { app } = newApp();
    const bodies = await Promise.all(
      ["p-hos", "p-loom", "p-other"].map(async (project) => {
        const response = await app.request("/v1/runs/run-1", { headers: headers("tok-t1-loom", project) });
        return { status: response.status, body: await response.json() };
      }),
    );
    for (const answer of bodies) expect(answer).toEqual({ status: 404, body: seed.idor.expect.body });
  });

  it("AC-2 the owner of the run still reads it (the 404 is isolation, not a broken route)", async () => {
    const { app } = newApp();
    const response = await app.request("/v1/runs/run-1", { headers: headers("tok-t1-qa", "p-hos") });
    expect(response.status).toBe(200);
    expect(parse(RunDetailSchema, await response.json()).ok).toBe(true);
  });

  it("AC-2 a p-hos list read by tok-t1-loom never carries p-hos fields", async () => {
    const { app } = newApp();
    const response = await app.request("/v1/runs", { headers: headers("tok-t1-loom", "p-loom") });
    const text = await response.text();
    expect(response.status).toBe(200);
    expect(text).toContain("run-loom-1");
    expect(text).not.toContain("HOS-1");
    expect(text).not.toContain("run-1\"");
  });
});
