// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { areasKeys } from "./areas";
import { inventoryKeys } from "./inventory";
import {
  scoutKeys,
  useApplyScout,
  useScoutResult,
  useStartScout,
} from "./scout";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("scout api", () => {
  it("AC-4 every scout key starts with the project id and the resource name", () => {
    expectProjectScoped(scoutKeys, "scout");
  });

  it("AC-5 useScoutResult parses /v1/scout/sc-1", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/scout/sc-1", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"id": "sc-1", "state": "ready"});
      }),
    );
    const data = await queryData(() => useScoutResult("sc-1"));
    expect(data).toMatchObject({"id": "sc-1", "state": "ready"});
    expect(seen?.pathname).toBe("/v1/scout/sc-1");
  });

  it("AC-5 useStartScout calls POST /v1/scout with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/scout", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "sc-2"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useStartScout(), {"scope": "repo"});
    expect(done.result).toEqual({"id": "sc-2"});
    expect(seen?.body).toEqual({"scope": "repo"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      scoutKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useApplyScout calls POST /v1/scout/sc-1/apply and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/scout/sc-1/apply", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "sc-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useApplyScout(), { id: "sc-1", body: {"proposalIds": ["p-1"]} });
    expect(done.result).toEqual({"id": "sc-1"});
    expect(seen?.body).toEqual({"proposalIds": ["p-1"]});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      scoutKeys.result(PROJECT, "sc-1"),
      areasKeys.all(PROJECT),
      inventoryKeys.all(PROJECT),
    ]);
  });

});
