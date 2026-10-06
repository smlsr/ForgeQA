// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  modelsKeys,
  useModelRoutes,
  useProbeModel,
  useSaveModelRoutes,
} from "./models";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("models api", () => {
  it("AC-4 every models key starts with the project id and the resource name", () => {
    expectProjectScoped(modelsKeys, "models");
  });

  it("AC-5 useModelRoutes parses /v1/models/routes", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/models/routes", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"id": "x-1"});
      }),
    );
    const data = await queryData(() => useModelRoutes());
    expect(data).toMatchObject({"id": "x-1"});
    expect(seen?.pathname).toBe("/v1/models/routes");
  });

  it("AC-5 useSaveModelRoutes calls PUT /v1/models/routes and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/models/routes", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"plan": "model-a"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useSaveModelRoutes(), {"plan": "model-a"});
    expect(done.result).toEqual({"plan": "model-a"});
    expect(seen?.body).toEqual({"plan": "model-a"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      modelsKeys.routes(PROJECT),
    ]);
  });

  it("AC-5 useProbeModel calls POST /v1/models/probe and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/models/probe", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ok": true}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useProbeModel(), {"model": "model-a"});
    expect(done.result).toEqual({"ok": true});
    expect(seen?.body).toEqual({"model": "model-a"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([]);
  });

});
