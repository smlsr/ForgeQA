// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  environmentsKeys,
  useCreateEnvironment,
  useEnvironments,
  useProbeEnvironment,
} from "./environments";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("environments api", () => {
  it("AC-4 every environments key starts with the project id and the resource name", () => {
    expectProjectScoped(environmentsKeys, "environments");
  });

  it("AC-5 useEnvironments parses /v1/environments and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/environments", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useEnvironments({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/environments");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateEnvironment calls POST /v1/environments with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/environments", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"name": "staging"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateEnvironment(), {"name": "staging", "baseUrl": "https://staging.example.test"});
    expect(done.result).toEqual({"name": "staging"});
    expect(seen?.body).toEqual({"name": "staging", "baseUrl": "https://staging.example.test"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      environmentsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useProbeEnvironment calls POST /v1/environments/staging/probe and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/environments/staging/probe", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ok": true}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useProbeEnvironment(), { name: "staging" });
    expect(done.result).toEqual({"ok": true});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      environmentsKeys.list(PROJECT),
    ]);
  });

});
