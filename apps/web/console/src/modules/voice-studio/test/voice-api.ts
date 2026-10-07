import { sseResponse } from "@forge-qa/testing/sse";
import type { MockState } from "@forge-qa/testing/state";
import { http, HttpResponse } from "msw";
import type { SetupServer } from "msw/node";
import { VOICE_SKILL_KEY } from "../../../app/nav";

/**
 * MSW handlers for the parts of /v1/voice/* the shared mock does not serve (compile, replay, promote,
 * route requests, artifact sources, PUT routes), shaped like cmd/qa-api/handlers/voice. They keep their data
 * in memory and record every call, so a test can assert what the screen sent.
 */

export interface Call {
  method: string;
  path: string;
  body: unknown;
  accept: string | null;
}

export interface VoiceFixture {
  scenarios: Record<string, unknown>[];
  routes: Record<string, unknown>[];
  sources: Record<string, unknown>[];
}

export const REFUND_TIMELINE = {
  id: "translation-refund-es-en",
  name: "translation-refund-es-en",
  acIds: ["AC-1", "AC-2"],
  route: "12345-deepl",
  languages: { caller: "es-MX", agent: "en-US" },
  turns: [
    { party: "caller", lang: "es-MX", text: "Hola, quiero un reembolso" },
    { party: "agent", lang: "en-US", text: "Sorry, what is the order number?", gapMs: 400 },
    { party: "caller", lang: "es-MX", text: "", dtmf: "12#", gapMs: 300 },
    { party: "agent", lang: "en-US", text: "Refund of 49.99 approved" },
  ],
  expectations: [
    { source: "TRANSCRIPT", location: "elements[].translated", op: "ContainsAnyI", expected: "refund|reembolso", acId: "AC-1" },
    { source: "STATS", location: "sessions[{APP.ClientCID}].telephony.dtmf_count", op: "=", expected: 3, acId: "AC-2" },
    { source: "SCORE", location: "analysis.csat_score.score", op: ">=", expected: 4, acId: "AC-1" },
  ],
  agentAssertions: [
    { kind: "wer", target: "caller turns", threshold: 0.15 },
    { kind: "judge", target: "translation adequacy", threshold: 4 },
    { kind: "timing", target: "tts_ttfa_ms", threshold: 700 },
  ],
};

export function scenarioRow(timeline: Record<string, unknown>, extra: Record<string, unknown> = {}): Record<string, unknown> {
  return { id: timeline["id"], name: timeline["name"], route: timeline["route"], status: "draft", timeline, ...extra };
}

const route = (dest: string, features: string[], languages: string[], costClass: string, extra: Record<string, unknown> = {}) => ({
  dest,
  features,
  languages,
  vendors: [],
  requiredSecrets: [],
  enabledIn: ["ci", "local"],
  costClass,
  ...extra,
});

export const ROUTES = [
  route("12345", ["translation"], ["en", "fr"], "low"),
  route("12345-dlp", ["dlp"], ["en"], "low"),
  route("12345-deepl", ["translation", "deepl", "deepgram_asr", "google_tts", "numbers"], ["en", "es"], "medium", { vendors: ["deepgram", "google", "deepl"] }),
  route("12345_assemblyaiASR_googleTTS_deepl", ["translation", "assemblyai_asr"], ["en", "es"], "high", { requiredSecrets: ["ASSEMBLYAI_API_KEY"], enabledIn: ["local"] }),
];

export const SOURCES = [
  {
    source: "TRANSCRIPT",
    objectSuffix: "",
    required: true,
    wellKnownPaths: [
      { path: "elements[].translated", valueType: "string" },
      { path: "elements[].text", valueType: "string" },
      { path: "lines", valueType: "int" },
    ],
  },
  {
    source: "STATS",
    objectSuffix: "_stats",
    required: true,
    wellKnownPaths: [
      { path: "legs", valueType: "int" },
      { path: "sessions[{APP.ClientCID}].telephony.dtmf_count", valueType: "int" },
    ],
  },
  { source: "QA", objectSuffix: "_qa", required: true, wellKnownPaths: [{ path: "intent_primary", valueType: "string" }] },
  { source: "SCORE", objectSuffix: "_score", required: true, wellKnownPaths: [{ path: "analysis.csat_score.score", valueType: "int" }] },
];

export const REPLAY_HTML = "<!doctype html><html><body><h1>Replay translation-refund-es-en</h1><p>twoway native</p></body></html>";

export const REPLAY_DOCUMENT = {
  version: 1,
  overall: "pass",
  verdicts: [
    { acId: "AC-1", status: "pass", tests: 2, failed: 0 },
    { acId: "AC-2", status: "fail", tests: 1, failed: 1 },
  ],
  native: [
    { name: "transcript-refund", source: "TRANSCRIPT", location: "elements[].translated", op: "ContainsAnyI", expected: "refund|reembolso", have: "refund approved", status: "pass", acId: "AC-1" },
    { name: "dtmf-count", source: "STATS", location: "sessions[x].telephony.dtmf_count", op: "=", expected: "3", have: "2", status: "fail", acId: "AC-2" },
  ],
  agent: [{ kind: "wer", target: "caller turns", threshold: 0.15, measured: 0.08, status: "pass", acId: "AC-1" }],
};

export interface VoiceApiOptions {
  scenarios?: Record<string, unknown>[];
  routes?: Record<string, unknown>[];
  sources?: Record<string, unknown>[];
  /** The compile answer; default is a clean 200. */
  compile?: (id: string) => { status: number; body: unknown };
  /** Cost class of nothing: the route catalog decides. Serve replay JSON, or only HTML like A-018. */
  replayJson?: boolean;
  runOverall?: string;
}

export interface VoiceApi {
  calls: Call[];
  fixture: VoiceFixture;
  /** Calls to /v1/voice/*. */
  voiceCalls: () => Call[];
  find: (method: string, pathPattern: RegExp) => Call[];
}

const json = (body: unknown, status = 200) => HttpResponse.json(body as Record<string, unknown>, { status });

async function bodyOf(request: Request): Promise<unknown> {
  const text = await request.text();
  return text === "" ? undefined : (JSON.parse(text) as unknown);
}

export function installVoiceApi(server: SetupServer, options: VoiceApiOptions = {}): VoiceApi {
  const calls: Call[] = [];
  const fixture: VoiceFixture = {
    scenarios: (options.scenarios ?? [scenarioRow(REFUND_TIMELINE, { status: "compiled" })]).map((row) => structuredClone(row)),
    routes: (options.routes ?? ROUTES).map((row) => structuredClone(row)),
    sources: (options.sources ?? SOURCES).map((row) => structuredClone(row)),
  };
  let runFinished = false;
  let nextId = 1;

  const record = async (request: Request): Promise<unknown> => {
    const url = new URL(request.url);
    const body = request.method === "GET" ? undefined : await bodyOf(request.clone());
    calls.push({ method: request.method, path: url.pathname, body, accept: request.headers.get("Accept") });
    return body;
  };
  const scenarioOf = (id: unknown) => fixture.scenarios.find((row) => row["id"] === id);

  server.use(
    http.get("*/v1/voice/scenarios", async ({ request }) => {
      await record(request);
      return json({ items: fixture.scenarios, nextCursor: null });
    }),
    http.post("*/v1/voice/scenarios", async ({ request }) => {
      const body = (await record(request)) as Record<string, unknown>;
      const id = `vs-new-${nextId++}`;
      const row = scenarioRow({ ...body, id });
      fixture.scenarios.push(row);
      return json(row, 201);
    }),
    http.get("*/v1/voice/scenarios/:id", async ({ request, params }) => {
      await record(request);
      const row = scenarioOf(params["id"]);
      return row === undefined ? json({ code: "not_found", message: "scenario not found" }, 404) : json(row);
    }),
    http.put("*/v1/voice/scenarios/:id", async ({ request, params }) => {
      const body = (await record(request)) as Record<string, unknown>;
      const row = scenarioOf(params["id"]);
      if (row === undefined) return json({ code: "not_found", message: "scenario not found" }, 404);
      const timeline: Record<string, unknown> = { ...body, id: row["id"] };
      const changed = JSON.stringify(timeline) !== JSON.stringify(row["timeline"]);
      Object.assign(row, { name: timeline["name"], route: timeline["route"], timeline, status: changed ? "draft" : row["status"] });
      return json(row);
    }),
    http.post("*/v1/voice/scenarios/:id/compile", async ({ request, params }) => {
      await record(request);
      const row = scenarioOf(params["id"]);
      if (row === undefined) return json({ code: "not_found", message: "scenario not found" }, 404);
      const custom = options.compile?.(String(params["id"]));
      if (custom !== undefined) {
        if (custom.status === 200) row["status"] = "compiled";
        return json(custom.body, custom.status);
      }
      row["status"] = "compiled";
      return json({ wavKey: "voice/p-hos/x/x.wav", templateKey: "voice/p-hos/x/x.template.json", lint: [], audioLength: 12.4, audioPackets: 620 });
    }),
    http.post("*/v1/voice/scenarios/:id/run", async ({ request, params }) => {
      await record(request);
      const row = scenarioOf(params["id"]);
      if (row === undefined) return json({ code: "not_found", message: "scenario not found" }, 404);
      row["lastRunId"] = "vr-1";
      row["status"] = "run";
      return json({ runId: "vr-1", status: "queued", scenarioId: row["id"] }, 202);
    }),
    http.get("*/v1/voice/scenarios/:id/replay", async ({ request }) => {
      await record(request);
      if (request.headers.get("Accept")?.includes("text/html")) {
        return new HttpResponse(REPLAY_HTML, { status: 200, headers: { "Content-Type": "text/html; charset=utf-8" } });
      }
      return options.replayJson === false ? new HttpResponse(REPLAY_HTML, { status: 200, headers: { "Content-Type": "text/html" } }) : json(REPLAY_DOCUMENT);
    }),
    http.post("*/v1/voice/scenarios/:id/promote", async ({ request, params }) => {
      await record(request);
      const row = scenarioOf(params["id"]);
      if (row === undefined) return json({ code: "not_found", message: "scenario not found" }, 404);
      row["status"] = "promoted";
      return json({ prUrl: "https://example.test/pull/42" }, 201);
    }),
    http.get("*/v1/voice/routes", async ({ request }) => {
      await record(request);
      return json({ items: fixture.routes, nextCursor: null });
    }),
    http.post("*/v1/voice/routes", async ({ request }) => {
      const body = (await record(request)) as Record<string, unknown>;
      fixture.routes.push(body);
      return json(body, 201);
    }),
    http.put("*/v1/voice/routes/:dest", async ({ request, params }) => {
      const body = (await record(request)) as Record<string, unknown>;
      const index = fixture.routes.findIndex((row) => row["dest"] === decodeURIComponent(String(params["dest"])));
      if (index < 0) return json({ code: "not_found", message: "route not found" }, 404);
      fixture.routes[index] = body;
      return json(body);
    }),
    http.get("*/v1/voice/artifact-sources", async ({ request }) => {
      await record(request);
      return json({ items: fixture.sources, nextCursor: null });
    }),
    http.post("*/v1/voice/artifact-sources", async ({ request }) => {
      const body = (await record(request)) as Record<string, unknown>;
      fixture.sources.push(body);
      return json(body, 201);
    }),
    http.post("*/v1/voice/route-requests", async ({ request }) => {
      const body = (await record(request)) as Record<string, unknown>;
      return json({ id: "rr-1", kind: "route_request", subject: body["dest"], state: "pending", markdown: "# Route request" }, 201);
    }),
    http.get("*/v1/runs/:id", async ({ params }) =>
      json({ id: params["id"], projectId: "p-hos", ticketRef: "voice:translation-refund-es-en", pass: 1, status: runFinished ? "done" : "running", overall: runFinished ? (options.runOverall ?? "pass") : "running" }),
    ),
    http.get("*/v1/runs/:id/stages", async ({ params }) =>
      json({ items: [{ id: `${String(params["id"])}-S10`, runId: params["id"], stage: "S10", status: runFinished ? "ok" : "awaiting", output: null, costUsdMicros: 0 }], nextCursor: null }),
    ),
    http.get("*/v1/runs/:id/events", ({ request, params }) => {
      calls.push({ method: request.method, path: new URL(request.url).pathname, body: undefined, accept: request.headers.get("Accept") });
      runFinished = true;
      const runId = String(params["id"]);
      return sseResponse(
        [
          { id: 1, event: "com.forgeqa.stage.completed", data: { runId, stage: "S10", status: "ok", costUsdMicros: 1200 } },
          { id: 2, event: "com.forgeqa.run.finished", data: { runId, overall: options.runOverall ?? "pass" } },
        ],
        { keepOpen: true, heartbeatMs: 60_000, signal: request.signal },
      );
    }),
  );

  return {
    calls,
    fixture,
    voiceCalls: () => calls.filter((call) => call.path.startsWith("/v1/voice/")),
    find: (method, pattern) => calls.filter((call) => call.method === method && pattern.test(call.path)),
  };
}

export function enableVoiceSkill(state: MockState, enabled = true): void {
  const row = state.store.skills.find((skill) => skill.projectId === "p-hos" && skill.skillKey === VOICE_SKILL_KEY);
  if (row === undefined) throw new Error("the seed has no voice skill row");
  row.enabled = enabled;
}
