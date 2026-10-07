import { describe, expect, it } from "vitest";
import { headers, newApp } from "./helpers";

const qa = headers("tok-t1-qa", "p-hos");

describe("POST /__reset", () => {
  it("AC-4 restores the seeded state after a change", async () => {
    const { app, state } = newApp();
    const cancel = await app.request("/v1/runs/run-running-1/cancel", { method: "POST", headers: qa });
    expect(cancel.status).toBe(200);
    const changed = (await (await app.request("/v1/runs/run-running-1", { headers: qa })).json()) as { status: string };
    expect(changed.status).toBe("cancelled");

    const reset = await app.request("/__reset", { method: "POST" });
    expect(reset.status).toBe(204);
    const restored = (await (await app.request("/v1/runs/run-running-1", { headers: qa })).json()) as { status: string };
    expect(restored.status).toBe("running");
    expect(state.violations).toEqual([]);
  });

  it("AC-4 removes created rows and restarts generated ids", async () => {
    const { app } = newApp();
    const start = () =>
      app.request("/v1/runs", { method: "POST", headers: { ...qa, "Content-Type": "application/json" }, body: JSON.stringify({ ticketRef: "HOS-1" }) });
    const first = (await (await start()).json()) as { id: string };
    await app.request("/__reset", { method: "POST" });
    expect((await app.request(`/v1/runs/${first.id}`, { headers: qa })).status).toBe(404);
    const second = (await (await start()).json()) as { id: string };
    expect(second.id).toBe(first.id);
  });

  it("AC-4 clears idempotency memory so the same key starts a new run", async () => {
    const { app } = newApp();
    const post = () =>
      app.request("/v1/runs", {
        method: "POST",
        headers: { ...qa, "Content-Type": "application/json", "Idempotency-Key": "once" },
        body: JSON.stringify({ ticketRef: "HOS-2" }),
      });
    const first = (await (await post()).json()) as { pass: number };
    await app.request("/__reset", { method: "POST" });
    const second = (await (await post()).json()) as { pass: number };
    expect(second.pass).toBe(first.pass);
  });

  it("AC-4 reset needs no token and only answers POST", async () => {
    const { app } = newApp();
    expect((await app.request("/__reset", { method: "POST" })).status).toBe(204);
    expect((await app.request("/__reset", { method: "GET" })).status).toBe(501);
  });
});
