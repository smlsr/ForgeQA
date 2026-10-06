// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  setupKeys,
  useScanSetup,
  useSetupState,
  useVerifySetup,
} from "./setup";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("setup api", () => {
  it("AC-4 every setup key starts with the project id and the resource name", () => {
    expectProjectScoped(setupKeys, "setup");
  });

  it("AC-5 useSetupState parses /v1/setup/state", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/setup/state", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"steps": []});
      }),
    );
    const data = await queryData(() => useSetupState());
    expect(data).toMatchObject({"steps": []});
    expect(seen?.pathname).toBe("/v1/setup/state");
  });

  it("AC-5 useVerifySetup calls POST /v1/setup/verify and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/setup/verify", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ok": true}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useVerifySetup(), {"step": "repo"});
    expect(done.result).toEqual({"ok": true});
    expect(seen?.body).toEqual({"step": "repo"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      setupKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useScanSetup calls POST /v1/setup/scan with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/setup/scan", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "scan-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useScanSetup(), undefined);
    expect(done.result).toEqual({"id": "scan-1"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      setupKeys.all(PROJECT),
    ]);
  });

});
