import { createSseParser } from "@forge-qa/platform/sse";
import { describe, expect, it } from "vitest";
import { runEvents } from "../src/handlers/runs";
import { setupMsw } from "../src/msw";
import { buildRun } from "../src/fixtures/runs";
import { eventsAfter, formatSseEvent, sseResponse, type SseEvent } from "../src/sse";
import { BASE, QA } from "./helpers";

setupMsw();

interface Parsed {
  id: string | undefined;
  type: string;
  data: unknown;
}

async function readAll(response: Response): Promise<Parsed[]> {
  const out: Parsed[] = [];
  const parser = createSseParser({ onMessage: (m) => out.push({ id: m.id, type: m.type, data: JSON.parse(m.data) as unknown }) });
  parser.push(await response.text());
  return out;
}

const sample: SseEvent[] = [
  { id: 1, event: "com.forgeqa.run.started", data: { runId: "r" } },
  { id: 2, event: "com.forgeqa.stage.completed", data: { stage: "S00" } },
  { id: 3, event: "com.forgeqa.run.finished", data: { overall: "pass" } },
];

describe("SSE helper", () => {
  it("AC-4 formats id, event and data lines the platform parser reads back", async () => {
    expect(formatSseEvent(sample[0]!)).toBe('id: 1\nevent: com.forgeqa.run.started\ndata: {"runId":"r"}\n\n');
    const parsed = await readAll(sseResponse(sample));
    expect(parsed.map((e) => [e.id, e.type])).toEqual([
      ["1", "com.forgeqa.run.started"],
      ["2", "com.forgeqa.stage.completed"],
      ["3", "com.forgeqa.run.finished"],
    ]);
    expect(parsed[2]?.data).toEqual({ overall: "pass" });
  });

  it("AC-4 sends text/event-stream headers and resumes after Last-Event-ID", async () => {
    const response = sseResponse(sample, { lastEventId: "2" });
    expect(response.headers.get("Content-Type")).toBe("text/event-stream");
    expect((await readAll(response)).map((e) => e.id)).toEqual(["3"]);
    expect(eventsAfter(sample, "abc")).toHaveLength(3);
    expect(eventsAfter(sample, null)).toHaveLength(3);
  });

  it("AC-4 a kept-open stream sends heartbeats and closes when the request is aborted", async () => {
    const controller = new AbortController();
    const response = sseResponse(sample.slice(0, 1), { keepOpen: true, heartbeatMs: 10, signal: controller.signal });
    const reader = response.body!.getReader();
    const decoder = new TextDecoder();
    let text = "";
    while (!text.includes(": heartbeat")) text += decoder.decode((await reader.read()).value);
    expect(text).toContain("id: 1");
    controller.abort();
    expect((await reader.read()).done).toBe(true);
  });

  it("AC-4 cancelling a kept-open stream stops its timer without error", async () => {
    const controller = new AbortController();
    const response = sseResponse([], { keepOpen: true, heartbeatMs: 10, signal: controller.signal });
    await response.body!.cancel();
    expect(() => controller.abort()).not.toThrow();
  });

  it("AC-4 run events follow the stage rows and end with run.finished for a finished run", () => {
    const events = runEvents(buildRun({ id: "run-e", overall: "pass" }));
    expect(events[0]?.event).toBe("com.forgeqa.run.started");
    expect(events.filter((e) => e.event === "com.forgeqa.stage.completed")).toHaveLength(13);
    expect(events.at(-1)?.event).toBe("com.forgeqa.run.finished");
    expect(events.map((e) => e.id)).toEqual(events.map((_, index) => index + 1));
  });
});

describe("GET /v1/runs/:id/events", () => {
  const open = (path: string, headers: Record<string, string> = {}) =>
    fetch(`${BASE}${path}`, { headers: { Authorization: `Bearer ${QA.token}`, "X-Forge-Project": QA.project, ...headers } });

  it("AC-4 streams a finished run and closes", async () => {
    const response = await open("/v1/runs/run-1/events");
    expect(response.headers.get("Content-Type")).toBe("text/event-stream");
    const events = await readAll(response);
    expect(events[0]?.type).toBe("com.forgeqa.run.started");
    expect(events.at(-1)?.type).toBe("com.forgeqa.run.finished");
  });

  it("AC-4 resumes from Last-Event-ID", async () => {
    const events = await readAll(await open("/v1/runs/run-1/events", { "Last-Event-ID": "14" }));
    expect(events.map((e) => e.type)).toEqual(["com.forgeqa.run.finished"]);
  });

  it("AC-4 a kicked-back run ends with run.kicked_back", async () => {
    const events = await readAll(await open("/v1/runs/run-kicked-1/events"));
    expect(events.at(-1)?.type).toBe("com.forgeqa.run.kicked_back");
  });

  it("AC-4 a running run stays open until the request is aborted", async () => {
    const controller = new AbortController();
    const response = await fetch(`${BASE}/v1/runs/run-running-1/events`, {
      signal: controller.signal,
      headers: { Authorization: `Bearer ${QA.token}`, "X-Forge-Project": QA.project },
    });
    const reader = response.body!.getReader();
    const first = new TextDecoder().decode((await reader.read()).value);
    expect(first).toContain("com.forgeqa.run.started");
    controller.abort();
    await expect(reader.read()).rejects.toThrow();
  });

  it("AC-2 another project's run is 404 and not a stream", async () => {
    const response = await fetch(`${BASE}/v1/runs/run-1/events`, { headers: { Authorization: "Bearer tok-t1-loom" } });
    expect(response.status).toBe(404);
  });
});
