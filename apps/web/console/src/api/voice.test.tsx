// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import { runsKeys } from "./runs";
import {
  useCompileVoiceScenario,
  useCreateVoiceArtifactSource,
  useCreateVoiceRoute,
  useCreateVoiceScenario,
  useDeleteVoiceScenario,
  usePromoteVoiceScenario,
  useRequestVoiceRoute,
  useRunVoiceScenario,
  useUpdateVoiceRoute,
  useUpdateVoiceScenario,
  useVoiceArtifactSources,
  useVoiceReplay,
  useVoiceRoutes,
  useVoiceScenario,
  useVoiceScenarios,
  voiceKeys,
} from "./voice";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("voice api", () => {
  it("AC-4 every voice key starts with the project id and the resource name", () => {
    expectProjectScoped(voiceKeys, "voice");
  });

  it("AC-5 useVoiceScenarios reads /v1/voice/scenarios through the shared handlers", async () => {
    const data = await queryData(() => useVoiceScenarios());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useVoiceScenario reads /v1/voice/scenarios/vs-1 through the shared handlers", async () => {
    const data = await queryData(() => useVoiceScenario("vs-1"));
    expect(data).toMatchObject({"id": "vs-1"});
  });

  it("AC-5 useVoiceReplay parses /v1/voice/scenarios/vs-1/replay", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/voice/scenarios/vs-1/replay", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"id": "vs-1", "turns": []});
      }),
    );
    const data = await queryData(() => useVoiceReplay("vs-1"));
    expect(data).toMatchObject({"id": "vs-1", "turns": []});
    expect(seen?.pathname).toBe("/v1/voice/scenarios/vs-1/replay");
  });

  it("AC-5 useVoiceRoutes reads /v1/voice/routes through the shared handlers", async () => {
    const data = await queryData(() => useVoiceRoutes());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useVoiceArtifactSources parses /v1/voice/artifact-sources and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/voice/artifact-sources", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useVoiceArtifactSources({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/voice/artifact-sources");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateVoiceScenario calls POST /v1/voice/scenarios on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useCreateVoiceScenario(), {"name": "Refund call", "route": "+15550100", "turns": [{"party": "caller", "lang": "en", "text": "I want a refund"}]});
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([
      voiceKeys.scenarios(PROJECT),
    ]);
  });

  it("AC-5 useUpdateVoiceScenario calls PUT /v1/voice/scenarios/vs-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/voice/scenarios/vs-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "vs-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateVoiceScenario(), { id: "vs-1", body: {"name": "Refund call v2"} });
    expect(done.result).toEqual({"id": "vs-1"});
    expect(seen?.body).toEqual({"name": "Refund call v2"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      voiceKeys.scenario(PROJECT, "vs-1"),
      voiceKeys.scenarios(PROJECT),
      voiceKeys.replay(PROJECT, "vs-1"),
    ]);
  });

  it("AC-5 useDeleteVoiceScenario calls DELETE /v1/voice/scenarios/vs-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/voice/scenarios/vs-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteVoiceScenario(), { id: "vs-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      voiceKeys.scenarios(PROJECT),
      voiceKeys.scenario(PROJECT, "vs-1"),
    ]);
  });

  it("AC-5 useCompileVoiceScenario calls POST /v1/voice/scenarios/vs-1/compile and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/voice/scenarios/vs-1/compile", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "vs-1", "lint": []}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useCompileVoiceScenario(), { id: "vs-1" });
    expect(done.result).toEqual({"id": "vs-1", "lint": []});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      voiceKeys.scenario(PROJECT, "vs-1"),
    ]);
  });

  it("AC-5 useRunVoiceScenario calls POST /v1/voice/scenarios/vs-1/run on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useRunVoiceScenario(), { id: "vs-1" });
    expect(done.result).toMatchObject({"scenarioId": "vs-1", "state": "queued"});
    expect(done.invalidated).toEqual([
      voiceKeys.scenario(PROJECT, "vs-1"),
      voiceKeys.replay(PROJECT, "vs-1"),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

  it("AC-5 usePromoteVoiceScenario calls POST /v1/voice/scenarios/vs-1/promote with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/voice/scenarios/vs-1/promote", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "vs-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => usePromoteVoiceScenario(), { id: "vs-1" });
    expect(done.result).toEqual({"id": "vs-1"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      voiceKeys.scenario(PROJECT, "vs-1"),
      voiceKeys.scenarios(PROJECT),
    ]);
  });

  it("AC-5 useCreateVoiceRoute calls POST /v1/voice/routes with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/voice/routes", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "+15550101"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateVoiceRoute(), {"dest": "+15550101"});
    expect(done.result).toEqual({"id": "+15550101"});
    expect(seen?.body).toEqual({"dest": "+15550101"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      voiceKeys.routes(PROJECT),
    ]);
  });

  it("AC-5 useUpdateVoiceRoute calls PUT /v1/voice/routes/%2B15550100 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/voice/routes/%2B15550100", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "+15550100"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateVoiceRoute(), { dest: "+15550100", body: {"agent": "support"} });
    expect(done.result).toEqual({"id": "+15550100"});
    expect(seen?.body).toEqual({"agent": "support"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      voiceKeys.routes(PROJECT),
    ]);
  });

  it("AC-5 useCreateVoiceArtifactSource calls POST /v1/voice/artifact-sources with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/voice/artifact-sources", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "src-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateVoiceArtifactSource(), {"kind": "bucket"});
    expect(done.result).toEqual({"id": "src-1"});
    expect(seen?.body).toEqual({"kind": "bucket"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      voiceKeys.artifactSources(PROJECT),
    ]);
  });

  it("AC-5 useRequestVoiceRoute calls POST /v1/voice/route-requests with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/voice/route-requests", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "rr-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useRequestVoiceRoute(), {"dest": "+15550102"});
    expect(done.result).toEqual({"id": "rr-1"});
    expect(seen?.body).toEqual({"dest": "+15550102"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      voiceKeys.routes(PROJECT),
    ]);
  });

});
