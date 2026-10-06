// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  configKeys,
  useApplicability,
  useConfigKind,
  useConfigOverview,
  useConfigRevisions,
  useRollbackConfig,
  useSaveApplicability,
  useSaveConfig,
  useSyncConfig,
} from "./config";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("config api", () => {
  it("AC-4 every config key starts with the project id and the resource name", () => {
    expectProjectScoped(configKeys, "config");
  });

  it("AC-5 useConfigOverview reads /v1/config through the shared handlers", async () => {
    const data = await queryData(() => useConfigOverview());
    expect(data).toMatchObject({});
  });

  it("AC-5 useConfigKind reads /v1/config/thresholds through the shared handlers", async () => {
    const data = await queryData(() => useConfigKind("thresholds"));
    expect(data).toMatchObject({"kind": "thresholds"});
  });

  it("AC-5 useConfigRevisions reads /v1/config/revisions through the shared handlers", async () => {
    const data = await queryData(() => useConfigRevisions());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useApplicability parses /v1/config/applicability", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/config/applicability", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"rules": []});
      }),
    );
    const data = await queryData(() => useApplicability());
    expect(data).toMatchObject({"rules": []});
    expect(seen?.pathname).toBe("/v1/config/applicability");
  });

  it("AC-5 useSaveConfig calls PUT /v1/config/thresholds on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useSaveConfig(), { kind: "thresholds", body: {"minPassRate": 0.9} });
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([
      configKeys.kind(PROJECT, "thresholds"),
      configKeys.overview(PROJECT),
      configKeys.revisions(PROJECT),
    ]);
  });

  it("AC-5 useRollbackConfig calls POST /v1/config/revisions/cr-1/rollback and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/config/revisions/cr-1/rollback", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "cr-3"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useRollbackConfig(), { id: "cr-1" });
    expect(done.result).toEqual({"id": "cr-3"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      configKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useSyncConfig calls POST /v1/config/sync with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/config/sync", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "job-3"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useSyncConfig(), {"direction": "pull"});
    expect(done.result).toEqual({"id": "job-3"});
    expect(seen?.body).toEqual({"direction": "pull"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      configKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useSaveApplicability calls PUT /v1/config/applicability and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/config/applicability", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"rules": []}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useSaveApplicability(), {"rules": []});
    expect(done.result).toEqual({"rules": []});
    expect(seen?.body).toEqual({"rules": []});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      configKeys.applicability(PROJECT),
    ]);
  });

});
