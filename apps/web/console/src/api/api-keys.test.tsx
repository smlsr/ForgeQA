// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  apiKeysKeys,
  useApiKeys,
  useCreateApiKey,
  useRevokeApiKey,
} from "./api-keys";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("api-keys api", () => {
  it("AC-4 every api-keys key starts with the project id and the resource name", () => {
    expectProjectScoped(apiKeysKeys, "api-keys");
  });

  it("AC-5 useApiKeys parses /v1/api-keys and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/api-keys", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useApiKeys({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/api-keys");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateApiKey calls POST /v1/api-keys with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/api-keys", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ak-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateApiKey(), {"name": "ci"});
    expect(done.result).toEqual({"id": "ak-1"});
    expect(seen?.body).toEqual({"name": "ci"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      apiKeysKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useRevokeApiKey calls DELETE /v1/api-keys/ak-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/api-keys/ak-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useRevokeApiKey(), { id: "ak-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      apiKeysKeys.list(PROJECT),
    ]);
  });

});
